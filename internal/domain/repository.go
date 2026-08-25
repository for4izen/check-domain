package domain

import (
	"context"
	"time"
)

// ListFilter represents query filters for fetching domains
type ListFilter struct {
	Status            *DomainStatus
	MonitorType       *MonitorType
	Priority          *DomainPriority
	MonitoringEnabled *bool
	Search            string
	Limit             int
	Offset            int
}

// DomainRepository defines database persistence operations for domains
type DomainRepository interface {
	Create(ctx context.Context, d *Domain) error
	GetByID(ctx context.Context, id uint64) (*Domain, error)
	GetByDomain(ctx context.Context, domainName string) (*Domain, error)
	Update(ctx context.Context, d *Domain) error
	Delete(ctx context.Context, id uint64) error
	List(ctx context.Context, filter ListFilter) ([]*Domain, int, error)
	GetDueForCheck(ctx context.Context, before time.Time, limit int) ([]*Domain, error)
	UpdateCheckResult(ctx context.Context, d *Domain, check *DomainCheck, events []DomainEvent) error
	GetDashboardStats(ctx context.Context) (map[string]int, error)
}

// CheckRepository defines persistence operations for check histories
type CheckRepository interface {
	Create(ctx context.Context, check *DomainCheck) error
	ListByDomain(ctx context.Context, domainID uint64, limit, offset int) ([]*DomainCheck, error)
}

// EventRepository defines persistence operations for domain events
type EventRepository interface {
	Create(ctx context.Context, event *DomainEvent) error
	CreateBatch(ctx context.Context, events []DomainEvent) error
	ListByDomain(ctx context.Context, domainID uint64, limit, offset int) ([]*DomainEvent, error)
}

// NotificationRepository defines deduplication and audit persistence for alerts
type NotificationRepository interface {
	ShouldSend(ctx context.Context, domainID uint64, channel, notifType, identifier string) (bool, error)
	RecordNotification(ctx context.Context, notif *DomainNotification) error
	MarkSent(ctx context.Context, id uint64) error
	MarkFailed(ctx context.Context, id uint64, errStr string) error
}
