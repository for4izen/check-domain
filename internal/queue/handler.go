package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"domain-monitor/internal/discord"
	"domain-monitor/internal/domain"
	"domain-monitor/internal/lock"
	"domain-monitor/internal/logging"
	"domain-monitor/internal/providers"
	"github.com/hibiken/asynq"
)

type TaskHandler struct {
	domainRepo       domain.DomainRepository
	providerManager  *providers.ProviderManager
	locker           lock.Locker
	notifier         *discord.Notifier
	detector         *domain.DomainChangeDetector
	asynqClient      *asynq.Client
	confirmDelay     time.Duration
}

func NewTaskHandler(
	domainRepo domain.DomainRepository,
	providerManager *providers.ProviderManager,
	locker lock.Locker,
	notifier *discord.Notifier,
	asynqClient *asynq.Client,
	confirmDelaySec int,
) *TaskHandler {
	if confirmDelaySec <= 0 {
		confirmDelaySec = 30
	}
	return &TaskHandler{
		domainRepo:      domainRepo,
		providerManager: providerManager,
		locker:          locker,
		notifier:        notifier,
		detector:        domain.NewDomainChangeDetector(),
		asynqClient:     asynqClient,
		confirmDelay:    time.Duration(confirmDelaySec) * time.Second,
	}
}

// HandleCheckDomain processes domain verification
func (h *TaskHandler) HandleCheckDomain(ctx context.Context, t *asynq.Task) error {
	var p CheckDomainPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("invalid payload: %w", err)
	}

	logger := logging.Fields{
		"domain_id": p.DomainID,
		"domain":    p.Domain,
		"task_id":   t.ResultWriter().TaskID(),
	}

	// 1. Acquire distributed lock with TTL (15s) to avoid duplicate concurrent checks
	token, acquired, err := h.locker.Acquire(ctx, fmt.Sprintf("domain:check:%s", p.Domain), 15*time.Second)
	if err != nil {
		logging.Warn("failed to query redis lock", append([]logging.Fields{logger}, logging.Fields{"error": err.Error()})...)
	} else if !acquired {
		logging.Info("domain check skipped, lock already acquired by another worker", logger)
		return nil
	}
	defer func() {
		if token != "" {
			_ = h.locker.Release(ctx, fmt.Sprintf("domain:check:%s", p.Domain), token)
		}
	}()

	// 2. Fetch current domain state from DB
	d, err := h.domainRepo.GetByID(ctx, p.DomainID)
	if err != nil {
		logging.Error("domain not found in database", append([]logging.Fields{logger}, logging.Fields{"error": err.Error()})...)
		return nil // Don't retry if deleted
	}

	if !d.MonitoringEnabled && !p.Manual {
		logging.Info("monitoring disabled for domain", logger)
		return nil
	}

	// 3. Query external provider (RDAP / Registro.br)
	checkResult, checkErr := h.providerManager.Check(ctx, d.Domain, d.TLD)
	if checkResult == nil {
		checkResult = &domain.DomainResult{
			Domain:       d.Domain,
			TLD:          d.TLD,
			Status:       domain.StatusError,
			ErrorCode:    "PROVIDER_NIL_RESPONSE",
			ErrorMessage: "External provider returned empty result",
			CheckedAt:    time.Now().UTC(),
		}
	}

	now := time.Now().UTC()

	// 4. Double check confirmation requirement:
	// If domain transitioned to AVAILABLE for a WANTED domain, dispatch double-check job instead of immediately alerting
	if checkResult.Status == domain.StatusAvailable && d.Status != domain.StatusAvailable && d.MonitorType == domain.MonitorWanted {
		logging.Info("first AVAILABLE check detected, scheduling confirmation job", logger)
		confirmTask, err := NewConfirmAvailabilityTask(d.ID, d.Domain, d.TLD, string(d.Status), h.confirmDelay)
		if err == nil && h.asynqClient != nil {
			_, _ = h.asynqClient.EnqueueContext(ctx, confirmTask)
		}
		// Do not emit BECAME_AVAILABLE yet; update check history & keep status pending
		return h.persistCheckResult(ctx, d, checkResult, nil, now)
	}

	// 5. Detect changes and state events
	events := h.detector.DetectChanges(d, checkResult)

	// 6. Handle Expiration Milestones (90, 60, 30, 15, 7, 3, 1, 0 days)
	crossedMilestones := domain.DetectCrossedMilestones(d.DaysUntilExpiration, checkResult.DaysUntilExpiration)
	for _, m := range crossedMilestones {
		_ = h.notifier.NotifyExpiringMilestone(ctx, d, m)
	}

	// 7. Dispatch Discord notifications for detected events
	for _, ev := range events {
		switch ev.EventType {
		case domain.EventDomainRenewed:
			if d.ExpiresAt != nil && checkResult.ExpiresAt != nil {
				_ = h.notifier.NotifyRenewed(ctx, d, *d.ExpiresAt, *checkResult.ExpiresAt)
			}
		case domain.EventEnteredPendingDelete, domain.EventEnteredRedemption, domain.EventDomainExpired,
			domain.EventEnteredCritical, domain.EventEnteredExpiring, domain.EventNameserversChanged, domain.EventRegistrarChanged:
			_ = h.notifier.NotifyStatusChange(ctx, d, ev)
		case domain.EventBecameAvailable:
			_ = h.notifier.NotifyAvailability(ctx, d, d.Status)
		}
	}

	// 8. Update DB with new state, check history, and events
	if err := h.persistCheckResult(ctx, d, checkResult, events, now); err != nil {
		logging.Error("failed to persist domain check result", append([]logging.Fields{logger}, logging.Fields{"error": err.Error()})...)
		return err
	}

	logging.Info("domain check completed successfully", append([]logging.Fields{logger}, logging.Fields{
		"status":      checkResult.Status,
		"provider":    checkResult.Provider,
		"duration_ms": checkResult.ResponseTime.Milliseconds(),
	})...)

	return checkErr
}

// HandleConfirmAvailability executes second independent check to confirm true availability
func (h *TaskHandler) HandleConfirmAvailability(ctx context.Context, t *asynq.Task) error {
	var p ConfirmAvailabilityPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("invalid confirm payload: %w", err)
	}

	logger := logging.Fields{
		"domain_id": p.DomainID,
		"domain":    p.Domain,
		"task_id":   t.ResultWriter().TaskID(),
	}

	d, err := h.domainRepo.GetByID(ctx, p.DomainID)
	if err != nil {
		return nil
	}

	// Execute second check
	secondResult, err := h.providerManager.Check(ctx, d.Domain, d.TLD)
	now := time.Now().UTC()

	if secondResult != nil && secondResult.Status == domain.StatusAvailable {
		logging.Info("DOUBLE CONFIRMATION SUCCESS: domain is confirmed AVAILABLE!", logger)

		events := []domain.DomainEvent{
			{
				DomainID:  d.ID,
				EventType: domain.EventBecameAvailable,
				OldValue:  map[string]interface{}{"status": p.PreviousStatus},
				NewValue:  map[string]interface{}{"status": domain.StatusAvailable},
				Metadata:  map[string]interface{}{"confirmed": true, "confirmation_delay": time.Since(p.FirstCheckedAt).String()},
				CreatedAt: now,
			},
		}

		// Fire High Priority Discord Webhook
		_ = h.notifier.NotifyAvailability(ctx, d, domain.DomainStatus(p.PreviousStatus))

		return h.persistCheckResult(ctx, d, secondResult, events, now)
	}

	logging.Warn("availability confirmation rejected: second check disagreed", append([]logging.Fields{logger}, logging.Fields{
		"first_status":  "AVAILABLE",
		"second_status": safeStatus(secondResult),
	})...)

	if secondResult != nil {
		return h.persistCheckResult(ctx, d, secondResult, nil, now)
	}

	return nil
}

func (h *TaskHandler) persistCheckResult(ctx context.Context, d *domain.Domain, result *domain.DomainResult, events []domain.DomainEvent, now time.Time) error {
	// Prepare check history entry
	respTimeMS := result.ResponseTime.Milliseconds()
	httpStatus := result.HTTPStatus

	check := &domain.DomainCheck{
		DomainID:            d.ID,
		Status:              result.Status,
		Registered:          result.Registered,
		Available:           result.Available,
		Registrar:           &result.Registrar,
		ExpiresAt:           result.ExpiresAt,
		DaysUntilExpiration: result.DaysUntilExpiration,
		Nameservers:         result.Nameservers,
		RegistryStatus:      result.RegistryStatuses,
		Provider:            &result.Provider,
		HTTPStatus:          &httpStatus,
		ResponseTimeMS:      &respTimeMS,
		CheckedAt:           result.CheckedAt,
		CreatedAt:           now,
	}
	if result.ErrorCode != "" {
		check.ErrorCode = &result.ErrorCode
		check.ErrorMessage = &result.ErrorMessage
	}

	// Update domain entity
	if d.FirstCheckedAt == nil {
		d.FirstCheckedAt = &now
	}
	d.LastCheckedAt = &now

	if result.Status == domain.StatusError {
		d.ConsecutiveErrors++
	} else {
		d.ConsecutiveErrors = 0
		if d.Status != result.Status {
			d.LastStatusChangeAt = &now
		}
		d.Status = result.Status
		d.Registered = result.Registered
		d.Available = result.Available
		if result.Registrar != "" {
			d.Registrar = &result.Registrar
		}
		if result.RegisteredAt != nil {
			d.RegisteredAt = result.RegisteredAt
		}
		if result.ExpiresAt != nil {
			d.ExpiresAt = result.ExpiresAt
		}
		if result.UpdatedAt != nil {
			d.RegistryUpdatedAt = result.UpdatedAt
		}
		d.DaysUntilExpiration = result.DaysUntilExpiration
		d.Nameservers = result.Nameservers
		d.RegistryStatus = result.RegistryStatuses
		d.Provider = &result.Provider
	}

	// Calculate next check timestamp
	nextCheck := domain.CalculateNextCheck(
		d.Status,
		d.MonitorType,
		d.Priority,
		d.DaysUntilExpiration,
		d.ConsecutiveErrors,
		now,
	)
	d.NextCheckAt = &nextCheck

	return h.domainRepo.UpdateCheckResult(ctx, d, check, events)
}

func safeStatus(res *domain.DomainResult) string {
	if res == nil {
		return "NIL"
	}
	return string(res.Status)
}
