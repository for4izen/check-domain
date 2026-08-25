package domain

import "time"

type MonitorType string

const (
	MonitorOwned  MonitorType = "OWNED"
	MonitorWanted MonitorType = "WANTED"
)

type DomainStatus string

const (
	StatusAvailable     DomainStatus = "AVAILABLE"
	StatusRegistered    DomainStatus = "REGISTERED"
	StatusExpiring      DomainStatus = "EXPIRING"
	StatusCritical      DomainStatus = "CRITICAL"
	StatusExpired       DomainStatus = "EXPIRED"
	StatusRedemption    DomainStatus = "REDEMPTION"
	StatusPendingDelete DomainStatus = "PENDING_DELETE"
	StatusUnknown       DomainStatus = "UNKNOWN"
	StatusError         DomainStatus = "ERROR"
)

type DomainPriority string

const (
	PriorityLow      DomainPriority = "LOW"
	PriorityNormal   DomainPriority = "NORMAL"
	PriorityHigh     DomainPriority = "HIGH"
	PriorityCritical DomainPriority = "CRITICAL"
)

type EventType string

const (
	EventStatusChanged       EventType = "STATUS_CHANGED"
	EventExpirationChanged   EventType = "EXPIRATION_CHANGED"
	EventDomainRenewed       EventType = "DOMAIN_RENEWED"
	EventRegistrarChanged    EventType = "REGISTRAR_CHANGED"
	EventNameserversChanged  EventType = "NAMESERVERS_CHANGED"
	EventEnteredExpiring     EventType = "ENTERED_EXPIRING"
	EventEnteredCritical     EventType = "ENTERED_CRITICAL"
	EventDomainExpired       EventType = "DOMAIN_EXPIRED"
	EventEnteredRedemption   EventType = "ENTERED_REDEMPTION"
	EventEnteredPendingDelete EventType = "ENTERED_PENDING_DELETE"
	EventBecameAvailable     EventType = "BECAME_AVAILABLE"
	EventCheckFailed         EventType = "CHECK_FAILED"
	EventCheckRecovered      EventType = "CHECK_RECOVERED"
)

// Domain represents a monitored domain entity in MySQL
type Domain struct {
	ID                          uint64         `json:"id"`
	Domain                      string         `json:"domain"`
	TLD                         string         `json:"tld"`
	MonitorType                 MonitorType    `json:"monitor_type"`
	Priority                    DomainPriority `json:"priority"`
	Status                      DomainStatus   `json:"status"`
	Registered                  *bool          `json:"registered"`
	Available                   *bool          `json:"available"`
	Registrar                   *string        `json:"registrar"`
	RegisteredAt                *time.Time     `json:"registered_at"`
	ExpiresAt                   *time.Time     `json:"expires_at"`
	RegistryUpdatedAt           *time.Time     `json:"registry_updated_at"`
	DaysUntilExpiration         *int           `json:"days_until_expiration"`
	Nameservers                 []string       `json:"nameservers"`
	RegistryStatus              []string       `json:"registry_status"`
	Provider                    *string        `json:"provider"`
	FirstCheckedAt              *time.Time     `json:"first_checked_at"`
	LastCheckedAt               *time.Time     `json:"last_checked_at"`
	NextCheckAt                 *time.Time     `json:"next_check_at"`
	LastStatusChangeAt          *time.Time     `json:"last_status_change_at"`
	ConsecutiveErrors           int            `json:"consecutive_errors"`
	MonitoringEnabled           bool           `json:"monitoring_enabled"`
	DiscordNotificationsEnabled bool           `json:"discord_notifications_enabled"`
	DiscordWebhookURL           *string        `json:"discord_webhook_url,omitempty"`
	CreatedAt                   time.Time      `json:"created_at"`
	UpdatedAt                   time.Time      `json:"updated_at"`
}

// DomainCheck represents a single check history entry
type DomainCheck struct {
	ID                  uint64       `json:"id"`
	DomainID            uint64       `json:"domain_id"`
	Status              DomainStatus `json:"status"`
	Registered          *bool        `json:"registered"`
	Available           *bool        `json:"available"`
	Registrar           *string      `json:"registrar"`
	ExpiresAt           *time.Time   `json:"expires_at"`
	DaysUntilExpiration *int         `json:"days_until_expiration"`
	Nameservers         []string     `json:"nameservers"`
	RegistryStatus      []string     `json:"registry_status"`
	Provider            *string      `json:"provider"`
	HTTPStatus          *int         `json:"http_status"`
	ResponseTimeMS      *int64       `json:"response_time_ms"`
	ErrorCode           *string      `json:"error_code"`
	ErrorMessage        *string      `json:"error_message"`
	CheckedAt           time.Time    `json:"checked_at"`
	CreatedAt           time.Time    `json:"created_at"`
}

// DomainEvent represents state change events for domains
type DomainEvent struct {
	ID        uint64                 `json:"id"`
	DomainID  uint64                 `json:"domain_id"`
	EventType EventType              `json:"event_type"`
	OldValue  map[string]interface{} `json:"old_value"`
	NewValue  map[string]interface{} `json:"new_value"`
	Metadata  map[string]interface{} `json:"metadata"`
	CreatedAt time.Time              `json:"created_at"`
}

// DomainNotification tracks sent alerts to prevent duplicate notifications
type DomainNotification struct {
	ID        uint64                 `json:"id"`
	DomainID  uint64                 `json:"domain_id"`
	Channel   string                 `json:"channel"`
	Type      string                 `json:"type"`
	Identifier string                `json:"identifier"`
	EventID   *uint64                `json:"event_id"`
	Payload   map[string]interface{} `json:"payload"`
	SentAt    *time.Time             `json:"sent_at"`
	FailedAt  *time.Time             `json:"failed_at"`
	Attempts  int                    `json:"attempts"`
	LastError *string                `json:"last_error"`
	CreatedAt time.Time              `json:"created_at"`
}

// DomainResult is the unified DTO returned by RDAP/Whois/Registry providers
type DomainResult struct {
	Domain              string
	TLD                 string
	Status              DomainStatus
	Registered          *bool
	Available           *bool
	Registrar           string
	RegisteredAt        *time.Time
	UpdatedAt           *time.Time
	ExpiresAt           *time.Time
	DaysUntilExpiration *int
	Nameservers         []string
	RegistryStatuses    []string
	Provider            string
	HTTPStatus          int
	ResponseTime        time.Duration
	CheckedAt           time.Time
	ErrorCode           string
	ErrorMessage        string
}
