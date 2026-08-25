package domain

import (
	"context"
	"errors"
	"fmt"
	"time"

	"domain-monitor/internal/logging"
)

var (
	ErrDomainNotFound  = errors.New("domain not found")
	ErrDomainDuplicate = errors.New("domain is already registered in monitor")
)

type ImportRequest struct {
	Domains           []string       `json:"domains"`
	MonitorType       MonitorType    `json:"monitor_type"`
	Priority          DomainPriority `json:"priority"`
	DiscordWebhookURL *string        `json:"discord_webhook_url,omitempty"`
}

type ImportResult struct {
	Total      int      `json:"total"`
	Created    int      `json:"created"`
	Duplicates int      `json:"duplicates"`
	Invalid    int      `json:"invalid"`
	Errors     []string `json:"errors,omitempty"`
}

type DomainService struct {
	repo      DomainRepository
	checkRepo CheckRepository
	eventRepo EventRepository
	detector  *DomainChangeDetector
}

func NewDomainService(repo DomainRepository, checkRepo CheckRepository, eventRepo EventRepository) *DomainService {
	return &DomainService{
		repo:      repo,
		checkRepo: checkRepo,
		eventRepo: eventRepo,
		detector:  NewDomainChangeDetector(),
	}
}

// Create validates, normalizes, and stores a new domain
func (s *DomainService) Create(ctx context.Context, rawDomain string, mType MonitorType, priority DomainPriority, webhookURL *string) (*Domain, error) {
	norm, err := NormalizeDomain(rawDomain)
	if err != nil {
		return nil, fmt.Errorf("domain validation failed: %w", err)
	}

	existing, _ := s.repo.GetByDomain(ctx, norm.Normalized)
	if existing != nil {
		return nil, ErrDomainDuplicate
	}

	if priority == "" {
		priority = PriorityNormal
	}
	if mType == "" {
		mType = MonitorWanted
	}

	now := time.Now().UTC()
	// Schedule immediate first check
	nextCheck := now

	d := &Domain{
		Domain:                      norm.Normalized,
		TLD:                         norm.TLD,
		MonitorType:                 mType,
		Priority:                    priority,
		Status:                      StatusUnknown,
		NextCheckAt:                 &nextCheck,
		MonitoringEnabled:           true,
		DiscordNotificationsEnabled: true,
		DiscordWebhookURL:           webhookURL,
		CreatedAt:                   now,
		UpdatedAt:                   now,
	}

	if err := s.repo.Create(ctx, d); err != nil {
		return nil, fmt.Errorf("failed to save domain: %w", err)
	}

	logging.Info("domain registered for monitoring", logging.Fields{
		"domain_id":    d.ID,
		"domain":       d.Domain,
		"tld":          d.TLD,
		"monitor_type": d.MonitorType,
		"priority":     d.Priority,
	})

	return d, nil
}

// ImportBatch handles bulk domain import with normalization and statistics reporting
func (s *DomainService) ImportBatch(ctx context.Context, req ImportRequest) (*ImportResult, error) {
	res := &ImportResult{
		Total: len(req.Domains),
	}

	if req.Priority == "" {
		req.Priority = PriorityNormal
	}
	if req.MonitorType == "" {
		req.MonitorType = MonitorWanted
	}

	for _, raw := range req.Domains {
		norm, err := NormalizeDomain(raw)
		if err != nil {
			res.Invalid++
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %s", raw, err.Error()))
			continue
		}

		existing, _ := s.repo.GetByDomain(ctx, norm.Normalized)
		if existing != nil {
			res.Duplicates++
			continue
		}

		now := time.Now().UTC()
		d := &Domain{
			Domain:                      norm.Normalized,
			TLD:                         norm.TLD,
			MonitorType:                 req.MonitorType,
			Priority:                    req.Priority,
			Status:                      StatusUnknown,
			NextCheckAt:                 &now,
			MonitoringEnabled:           true,
			DiscordNotificationsEnabled: true,
			DiscordWebhookURL:           req.DiscordWebhookURL,
			CreatedAt:                   now,
			UpdatedAt:                   now,
		}

		if err := s.repo.Create(ctx, d); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: failed to save to database: %s", norm.Normalized, err.Error()))
			continue
		}

		res.Created++
	}

	return res, nil
}

func (s *DomainService) GetByID(ctx context.Context, id uint64) (*Domain, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *DomainService) List(ctx context.Context, filter ListFilter) ([]*Domain, int, error) {
	return s.repo.List(ctx, filter)
}

func (s *DomainService) Update(ctx context.Context, d *Domain) error {
	return s.repo.Update(ctx, d)
}

func (s *DomainService) Delete(ctx context.Context, id uint64) error {
	return s.repo.Delete(ctx, id)
}

func (s *DomainService) GetDashboardStats(ctx context.Context) (map[string]int, error) {
	return s.repo.GetDashboardStats(ctx)
}

func (s *DomainService) GetChecks(ctx context.Context, domainID uint64, limit, offset int) ([]*DomainCheck, error) {
	return s.checkRepo.ListByDomain(ctx, domainID, limit, offset)
}

func (s *DomainService) GetEvents(ctx context.Context, domainID uint64, limit, offset int) ([]*DomainEvent, error) {
	return s.eventRepo.ListByDomain(ctx, domainID, limit, offset)
}
