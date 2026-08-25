package rdap

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"domain-monitor/internal/domain"
)

// RDAPResponse represents standard RFC 7483 domain response
type RDAPResponse struct {
	Handle      string          `json:"handle"`
	LdhName     string          `json:"ldhName"`
	UnicodeName string          `json:"unicodeName"`
	Status      []string        `json:"status"`
	Entities    []RDAPEntity    `json:"entities"`
	Events      []RDAPEvent     `json:"events"`
	Nameservers []RDAPNameserver `json:"nameservers"`
	Port43      string          `json:"port43"`
	ErrorCode   int             `json:"errorCode"`
	Title       string          `json:"title"`
	Description []string        `json:"description"`
}

type RDAPEntity struct {
	Handle string   `json:"handle"`
	Roles  []string `json:"roles"`
	Vcard  []interface{} `json:"vcardArray"`
	PublicID []struct {
		Type       string `json:"type"`
		Identifier string `json:"identifier"`
	} `json:"publicIds"`
}

type RDAPEvent struct {
	EventAction string `json:"eventAction"`
	EventDate   string `json:"eventDate"`
	EventActor  string `json:"eventActor"`
}

type RDAPNameserver struct {
	LdhName string `json:"ldhName"`
}

// ParseRDAPResponse converts JSON raw bytes to domain.DomainResult
func ParseRDAPResponse(domainName, tld string, rawBody []byte, httpStatus int, responseTime time.Duration) *domain.DomainResult {
	checkedAt := time.Now().UTC()
	result := &domain.DomainResult{
		Domain:       domainName,
		TLD:          tld,
		Provider:     "RDAP",
		HTTPStatus:   httpStatus,
		ResponseTime: responseTime,
		CheckedAt:    checkedAt,
		Status:       domain.StatusUnknown,
	}

	if httpStatus == 404 {
		isRegistered := false
		isAvailable := true
		result.Registered = &isRegistered
		result.Available = &isAvailable
		result.Status = domain.StatusAvailable
		return result
	}

	if httpStatus < 200 || httpStatus >= 300 {
		result.Status = domain.StatusError
		result.ErrorCode = "HTTP_ERROR"
		result.ErrorMessage = string(rawBody)
		return result
	}

	var resp RDAPResponse
	if err := json.Unmarshal(rawBody, &resp); err != nil {
		result.Status = domain.StatusError
		result.ErrorCode = "INVALID_JSON"
		result.ErrorMessage = err.Error()
		return result
	}

	// 1. Process Nameservers
	for _, ns := range resp.Nameservers {
		if ns.LdhName != "" {
			result.Nameservers = append(result.Nameservers, strings.ToLower(ns.LdhName))
		}
	}

	// 2. Process Registry Statuses
	for _, s := range resp.Status {
		statusClean := strings.ToLower(strings.TrimSpace(s))
		if statusClean != "" {
			result.RegistryStatuses = append(result.RegistryStatuses, statusClean)
		}
	}

	// 3. Process Events (registration, expiration, update)
	for _, ev := range resp.Events {
		parsedTime, err := parseRDAPDate(ev.EventDate)
		if err != nil {
			continue
		}

		switch strings.ToLower(ev.EventAction) {
		case "registration":
			result.RegisteredAt = &parsedTime
		case "expiration":
			result.ExpiresAt = &parsedTime
		case "last changed", "last update", "last updated":
			result.UpdatedAt = &parsedTime
		}
	}

	// 4. Process Registrar Entity
	result.Registrar = extractRegistrar(resp.Entities)

	// 5. Derive DomainStatus and Availability
	isRegistered := true
	isAvailable := false
	result.Registered = &isRegistered
	result.Available = &isAvailable

	// Compute days until expiration
	if result.ExpiresAt != nil {
		days := int(result.ExpiresAt.Sub(checkedAt).Hours() / 24)
		result.DaysUntilExpiration = &days
	}

	result.Status = deriveStatus(result.RegistryStatuses, result.DaysUntilExpiration)

	return result
}

func parseRDAPDate(dateStr string) (time.Time, error) {
	formats := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05Z",
		"2006-01-02T15:04:05.999999999Z07:00",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
	}

	for _, format := range formats {
		if t, err := time.Parse(format, dateStr); err == nil {
			return t.UTC(), nil
		}
	}

	return time.Time{}, fmt.Errorf("unable to parse date: %s", dateStr)
}

func extractRegistrar(entities []RDAPEntity) string {
	for _, ent := range entities {
		isRegistrar := false
		for _, r := range ent.Roles {
			if strings.EqualFold(r, "registrar") {
				isRegistrar = true
				break
			}
		}
		if isRegistrar {
			// Extract from vcardArray if available
			if len(ent.Vcard) > 1 {
				if vcardFields, ok := ent.Vcard[1].([]interface{}); ok {
					for _, item := range vcardFields {
						if fieldArr, ok := item.([]interface{}); ok && len(fieldArr) >= 4 {
							if fieldName, ok := fieldArr[0].(string); ok && strings.EqualFold(fieldName, "fn") {
								if fnVal, ok := fieldArr[3].(string); ok && fnVal != "" {
									return fnVal
								}
							}
						}
					}
				}
			}

			if ent.Handle != "" {
				return ent.Handle
			}
		}
	}
	return ""
}

func deriveStatus(registryStatuses []string, daysUntilExp *int) domain.DomainStatus {
	// Check specific registry statuses first
	for _, st := range registryStatuses {
		switch {
		case strings.Contains(st, "pending delete"), strings.Contains(st, "pendingdelete"):
			return domain.StatusPendingDelete
		case strings.Contains(st, "redemption"), strings.Contains(st, "redemptionperiod"):
			return domain.StatusRedemption
		case strings.Contains(st, "renew period"), strings.Contains(st, "autorenewperiod"), strings.Contains(st, "expired"):
			return domain.StatusExpired
		}
	}

	// Check expiration days
	if daysUntilExp != nil {
		days := *daysUntilExp
		if days < 0 {
			return domain.StatusExpired
		} else if days <= 7 {
			return domain.StatusCritical
		} else if days <= 30 {
			return domain.StatusExpiring
		}
	}

	return domain.StatusRegistered
}
