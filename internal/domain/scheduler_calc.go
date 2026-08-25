package domain

import (
	"math/rand"
	"time"
)

// CalculateNextCheck computes the next verification time based on status, expiration days, priority, and errors
func CalculateNextCheck(
	status DomainStatus,
	monitorType MonitorType,
	priority DomainPriority,
	daysUntilExpiration *int,
	consecutiveErrors int,
	now time.Time,
) time.Time {
	// If consecutive errors, apply exponential backoff with jitter
	if consecutiveErrors > 0 {
		return calculateErrorBackoff(consecutiveErrors, now)
	}

	var interval time.Duration

	// 1. Status-driven intervals
	switch status {
	case StatusPendingDelete:
		interval = 3 * time.Hour
	case StatusRedemption:
		interval = 6 * time.Hour
	case StatusExpired:
		interval = 12 * time.Hour
	case StatusCritical:
		interval = 6 * time.Hour
	case StatusExpiring:
		interval = 12 * time.Hour
	case StatusAvailable:
		if monitorType == MonitorWanted {
			interval = 2 * time.Hour
		} else {
			interval = 24 * time.Hour
		}
	default:
		// 2. Expiration-driven intervals for registered/healthy domains
		if daysUntilExpiration != nil {
			days := *daysUntilExpiration
			switch {
			case days <= 7:
				interval = 12 * time.Hour
			case days <= 30:
				interval = 24 * time.Hour
			case days <= 90:
				interval = 3 * 24 * time.Hour // 3 days
			case days <= 180:
				interval = 5 * 24 * time.Hour // 5 days
			default:
				interval = 7 * 24 * time.Hour // 7 days (> 180 days)
			}
		} else {
			interval = 24 * time.Hour
		}
	}

	// 3. Priority multiplier
	switch priority {
	case PriorityCritical:
		interval = time.Duration(float64(interval) * 0.4) // 60% faster
	case PriorityHigh:
		interval = time.Duration(float64(interval) * 0.7) // 30% faster
	case PriorityLow:
		interval = time.Duration(float64(interval) * 1.5) // 50% slower
	case PriorityNormal:
		// Default
	}

	// Enforce min & max bounds
	minInterval := 30 * time.Minute
	if monitorType == MonitorWanted && (status == StatusPendingDelete || priority == PriorityCritical) {
		minInterval = 15 * time.Minute
	}
	if interval < minInterval {
		interval = minInterval
	}
	if interval > 14*24*time.Hour {
		interval = 14 * 24 * time.Hour
	}

	// Add ±5% random jitter to avoid thundering herd on external RDAP servers
	jitterRange := int64(interval / 20) // 5%
	if jitterRange > 0 {
		jitter := time.Duration(rand.Int63n(jitterRange*2) - jitterRange)
		interval += jitter
	}

	return now.Add(interval)
}

func calculateErrorBackoff(consecutiveErrors int, now time.Time) time.Time {
	var backoff time.Duration

	switch consecutiveErrors {
	case 1:
		backoff = 1 * time.Minute
	case 2:
		backoff = 5 * time.Minute
	case 3:
		backoff = 15 * time.Minute
	case 4:
		backoff = 1 * time.Hour
	case 5:
		backoff = 4 * time.Hour
	default:
		backoff = 12 * time.Hour
	}

	// Add random jitter between 0 and 20%
	jitter := time.Duration(rand.Int63n(int64(backoff) / 5))
	return now.Add(backoff + jitter)
}
