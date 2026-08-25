package domain

import (
	"reflect"
	"sort"
	"time"
)

var ExpirationMilestones = []int{90, 60, 30, 15, 7, 3, 1, 0}

// DomainChangeDetector analyzes the delta between previous and current state
type DomainChangeDetector struct{}

func NewDomainChangeDetector() *DomainChangeDetector {
	return &DomainChangeDetector{}
}

// DetectChanges compares old domain state with new check result and generates domain events
func (d *DomainChangeDetector) DetectChanges(old *Domain, result *DomainResult) []DomainEvent {
	var events []DomainEvent

	if old == nil || result == nil {
		return events
	}

	// 1. Check Failure or Recovery
	if result.Status == StatusError {
		events = append(events, DomainEvent{
			DomainID:  old.ID,
			EventType: EventCheckFailed,
			OldValue:  map[string]interface{}{"status": old.Status},
			NewValue:  map[string]interface{}{"status": result.Status, "error": result.ErrorMessage, "code": result.ErrorCode},
			Metadata:  map[string]interface{}{"provider": result.Provider, "http_status": result.HTTPStatus},
			CreatedAt: result.CheckedAt,
		})
		return events
	}

	if old.ConsecutiveErrors > 0 && result.Status != StatusError && result.Status != StatusUnknown {
		events = append(events, DomainEvent{
			DomainID:  old.ID,
			EventType: EventCheckRecovered,
			OldValue:  map[string]interface{}{"consecutive_errors": old.ConsecutiveErrors},
			NewValue:  map[string]interface{}{"status": result.Status},
			Metadata:  map[string]interface{}{"provider": result.Provider},
			CreatedAt: result.CheckedAt,
		})
	}

	// 2. Status Changed
	if old.Status != StatusUnknown && old.Status != result.Status {
		events = append(events, DomainEvent{
			DomainID:  old.ID,
			EventType: EventStatusChanged,
			OldValue:  map[string]interface{}{"status": old.Status},
			NewValue:  map[string]interface{}{"status": result.Status},
			Metadata:  map[string]interface{}{"provider": result.Provider},
			CreatedAt: result.CheckedAt,
		})

		// Specific state transition events
		switch result.Status {
		case StatusExpiring:
			events = append(events, DomainEvent{
				DomainID:  old.ID,
				EventType: EventEnteredExpiring,
				OldValue:  map[string]interface{}{"status": old.Status},
				NewValue:  map[string]interface{}{"status": result.Status},
				CreatedAt: result.CheckedAt,
			})
		case StatusCritical:
			events = append(events, DomainEvent{
				DomainID:  old.ID,
				EventType: EventEnteredCritical,
				OldValue:  map[string]interface{}{"status": old.Status},
				NewValue:  map[string]interface{}{"status": result.Status},
				CreatedAt: result.CheckedAt,
			})
		case StatusExpired:
			events = append(events, DomainEvent{
				DomainID:  old.ID,
				EventType: EventDomainExpired,
				OldValue:  map[string]interface{}{"status": old.Status},
				NewValue:  map[string]interface{}{"status": result.Status},
				CreatedAt: result.CheckedAt,
			})
		case StatusRedemption:
			events = append(events, DomainEvent{
				DomainID:  old.ID,
				EventType: EventEnteredRedemption,
				OldValue:  map[string]interface{}{"status": old.Status},
				NewValue:  map[string]interface{}{"status": result.Status},
				CreatedAt: result.CheckedAt,
			})
		case StatusPendingDelete:
			events = append(events, DomainEvent{
				DomainID:  old.ID,
				EventType: EventEnteredPendingDelete,
				OldValue:  map[string]interface{}{"status": old.Status},
				NewValue:  map[string]interface{}{"status": result.Status},
				CreatedAt: result.CheckedAt,
			})
		case StatusAvailable:
			events = append(events, DomainEvent{
				DomainID:  old.ID,
				EventType: EventBecameAvailable,
				OldValue:  map[string]interface{}{"status": old.Status},
				NewValue:  map[string]interface{}{"status": result.Status},
				CreatedAt: result.CheckedAt,
			})
		}
	}

	// 3. Expiration / Renewal Check
	if result.ExpiresAt != nil && old.ExpiresAt != nil {
		oldExp := old.ExpiresAt.Truncate(24 * time.Hour)
		newExp := result.ExpiresAt.Truncate(24 * time.Hour)

		if newExp.After(oldExp) {
			// Domain renewed!
			events = append(events, DomainEvent{
				DomainID:  old.ID,
				EventType: EventDomainRenewed,
				OldValue:  map[string]interface{}{"expires_at": old.ExpiresAt.Format(time.RFC3339)},
				NewValue:  map[string]interface{}{"expires_at": result.ExpiresAt.Format(time.RFC3339)},
				Metadata:  map[string]interface{}{"days_added": int(newExp.Sub(oldExp).Hours() / 24)},
				CreatedAt: result.CheckedAt,
			})
		} else if !newExp.Equal(oldExp) {
			events = append(events, DomainEvent{
				DomainID:  old.ID,
				EventType: EventExpirationChanged,
				OldValue:  map[string]interface{}{"expires_at": old.ExpiresAt.Format(time.RFC3339)},
				NewValue:  map[string]interface{}{"expires_at": result.ExpiresAt.Format(time.RFC3339)},
				CreatedAt: result.CheckedAt,
			})
		}
	}

	// 4. Registrar Change
	if result.Registrar != "" && old.Registrar != nil && *old.Registrar != "" && *old.Registrar != result.Registrar {
		events = append(events, DomainEvent{
			DomainID:  old.ID,
			EventType: EventRegistrarChanged,
			OldValue:  map[string]interface{}{"registrar": *old.Registrar},
			NewValue:  map[string]interface{}{"registrar": result.Registrar},
			CreatedAt: result.CheckedAt,
		})
	}

	// 5. Nameservers Change
	if len(result.Nameservers) > 0 && len(old.Nameservers) > 0 {
		oldNS := append([]string{}, old.Nameservers...)
		newNS := append([]string{}, result.Nameservers...)
		sort.Strings(oldNS)
		sort.Strings(newNS)

		if !reflect.DeepEqual(oldNS, newNS) {
			events = append(events, DomainEvent{
				DomainID:  old.ID,
				EventType: EventNameserversChanged,
				OldValue:  map[string]interface{}{"nameservers": old.Nameservers},
				NewValue:  map[string]interface{}{"nameservers": result.Nameservers},
				CreatedAt: result.CheckedAt,
			})
		}
	}

	return events
}

// DetectCrossedMilestones detects which expiration milestone (90, 60, 30, 15, 7, 3, 1, 0) was crossed
func DetectCrossedMilestones(oldDays *int, newDays *int) []int {
	if newDays == nil {
		return nil
	}

	var crossed []int
	newVal := *newDays

	for _, m := range ExpirationMilestones {
		if oldDays == nil {
			// First check: alert if currently at or below milestone
			if newVal <= m && newVal >= m-2 {
				crossed = append(crossed, m)
			}
		} else {
			oldVal := *oldDays
			// Crossed milestone threshold: previously > m and now <= m
			if oldVal > m && newVal <= m {
				crossed = append(crossed, m)
			}
		}
	}

	return crossed
}
