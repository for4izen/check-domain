package queue

import (
	"encoding/json"
	"time"

	"github.com/hibiken/asynq"
)

const (
	TypeCheckDomain         = "domain:check"
	TypeConfirmAvailability = "domain:confirm_availability"
	TypeDiscordNotify       = "discord:notify"
)

type CheckDomainPayload struct {
	DomainID uint64 `json:"domain_id"`
	Domain   string `json:"domain"`
	TLD      string `json:"tld"`
	Manual   bool   `json:"manual"`
}

type ConfirmAvailabilityPayload struct {
	DomainID       uint64              `json:"domain_id"`
	Domain         string              `json:"domain"`
	TLD            string              `json:"tld"`
	PreviousStatus string              `json:"previous_status"`
	FirstCheckedAt time.Time           `json:"first_checked_at"`
}

type DiscordNotifyPayload struct {
	DomainID   uint64 `json:"domain_id"`
	EventType  string `json:"event_type"`
	Payload    []byte `json:"payload"`
}

func NewCheckDomainTask(domainID uint64, domainName, tld string, manual bool) (*asynq.Task, error) {
	payload, err := json.Marshal(CheckDomainPayload{
		DomainID: domainID,
		Domain:   domainName,
		TLD:      tld,
		Manual:   manual,
	})
	if err != nil {
		return nil, err
	}

	opts := []asynq.Option{
		asynq.MaxRetry(3),
		asynq.Timeout(30 * time.Second),
	}
	if manual {
		opts = append(opts, asynq.Queue("critical"))
	} else {
		opts = append(opts, asynq.Queue("default"))
	}

	return asynq.NewTask(TypeCheckDomain, payload, opts...), nil
}

func NewConfirmAvailabilityTask(domainID uint64, domainName, tld string, prevStatus string, delay time.Duration) (*asynq.Task, error) {
	payload, err := json.Marshal(ConfirmAvailabilityPayload{
		DomainID:       domainID,
		Domain:         domainName,
		TLD:            tld,
		PreviousStatus: prevStatus,
		FirstCheckedAt: time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}

	return asynq.NewTask(TypeConfirmAvailability, payload,
		asynq.ProcessIn(delay),
		asynq.MaxRetry(2),
		asynq.Queue("critical"),
		asynq.Timeout(30*time.Second),
	), nil
}
