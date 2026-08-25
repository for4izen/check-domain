package domain_test

import (
	"testing"
	"time"

	"domain-monitor/internal/domain"
)

func TestNormalizeDomain(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expected    string
		expectedTLD string
		expectErr   bool
	}{
		{
			name:        "Standard domain with spaces and uppercase",
			input:       "   JAOAOA.PRO   ",
			expected:    "jaoaoa.pro",
			expectedTLD: "pro",
			expectErr:   false,
		},
		{
			name:        "Domain with http scheme",
			input:       "http://elitecoins.net/test?query=123",
			expected:    "elitecoins.net",
			expectedTLD: "net",
			expectErr:   false,
		},
		{
			name:        "Domain with https scheme and port",
			input:       "https://empresa.com.br:8080/caminho",
			expected:    "empresa.com.br",
			expectedTLD: "com.br",
			expectErr:   false,
		},
		{
			name:        "Multi-part ccTLD org.uk",
			input:       "charity.org.uk",
			expected:    "charity.org.uk",
			expectedTLD: "org.uk",
			expectErr:   false,
		},
		{
			name:        "IDN Domain (Punycode)",
			input:       "münchen.de",
			expected:    "xn--mnchen-3ya.de",
			expectedTLD: "de",
			expectErr:   false,
		},
		{
			name:      "Reject IPv4",
			input:     "192.168.1.1",
			expectErr: true,
		},
		{
			name:      "Reject IPv6",
			input:     "2001:db8::1",
			expectErr: true,
		},
		{
			name:      "Reject localhost",
			input:     "localhost",
			expectErr: true,
		},
		{
			name:      "Reject empty",
			input:     "   ",
			expectErr: true,
		},
		{
			name:      "Reject invalid characters",
			input:     "invalid!@#domain.com",
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := domain.NormalizeDomain(tt.input)
			if tt.expectErr {
				if err == nil {
					t.Fatalf("expected error for input %q, got nil", tt.input)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error for input %q: %v", tt.input, err)
			}

			if res.Normalized != tt.expected {
				t.Errorf("expected normalized %q, got %q", tt.expected, res.Normalized)
			}

			if res.TLD != tt.expectedTLD {
				t.Errorf("expected TLD %q, got %q", tt.expectedTLD, res.TLD)
			}
		})
	}
}

func TestDomainChangeDetector(t *testing.T) {
	detector := domain.NewDomainChangeDetector()
	now := time.Now().UTC()

	t.Run("Status Change - Pending Delete to Available", func(t *testing.T) {
		old := &domain.Domain{
			ID:     1,
			Domain: "jaoaoa.pro",
			Status: domain.StatusPendingDelete,
		}

		isAvail := true
		isReg := false
		result := &domain.DomainResult{
			Domain:    "jaoaoa.pro",
			Status:    domain.StatusAvailable,
			Available: &isAvail,
			Registered: &isReg,
			CheckedAt: now,
		}

		events := detector.DetectChanges(old, result)
		hasAvailableEvent := false
		for _, e := range events {
			if e.EventType == domain.EventBecameAvailable {
				hasAvailableEvent = true
			}
		}

		if !hasAvailableEvent {
			t.Errorf("expected EventBecameAvailable event, got %v", events)
		}
	})

	t.Run("Domain Renewal Detection", func(t *testing.T) {
		oldExp := now.Add(10 * 24 * time.Hour)
		newExp := now.Add(375 * 24 * time.Hour)

		old := &domain.Domain{
			ID:        2,
			Domain:    "elitecoins.net",
			Status:    domain.StatusRegistered,
			ExpiresAt: &oldExp,
		}

		isReg := true
		result := &domain.DomainResult{
			Domain:     "elitecoins.net",
			Status:     domain.StatusRegistered,
			Registered: &isReg,
			ExpiresAt:  &newExp,
			CheckedAt:  now,
		}

		events := detector.DetectChanges(old, result)
		hasRenewedEvent := false
		for _, e := range events {
			if e.EventType == domain.EventDomainRenewed {
				hasRenewedEvent = true
			}
		}

		if !hasRenewedEvent {
			t.Errorf("expected EventDomainRenewed event, got %v", events)
		}
	})

	t.Run("Nameservers Change Detection", func(t *testing.T) {
		old := &domain.Domain{
			ID:          3,
			Domain:      "empresa.com.br",
			Status:      domain.StatusRegistered,
			Nameservers: []string{"ns1.oldhost.com", "ns2.oldhost.com"},
		}

		result := &domain.DomainResult{
			Domain:      "empresa.com.br",
			Status:      domain.StatusRegistered,
			Nameservers: []string{"ns1.cloudflare.com", "ns2.cloudflare.com"},
			CheckedAt:   now,
		}

		events := detector.DetectChanges(old, result)
		hasNSChanged := false
		for _, e := range events {
			if e.EventType == domain.EventNameserversChanged {
				hasNSChanged = true
			}
		}

		if !hasNSChanged {
			t.Errorf("expected EventNameserversChanged event, got %v", events)
		}
	})
}

func TestDetectCrossedMilestones(t *testing.T) {
	oldDays := 35
	newDays := 28

	crossed := domain.DetectCrossedMilestones(&oldDays, &newDays)
	if len(crossed) != 1 || crossed[0] != 30 {
		t.Errorf("expected milestone 30 to be crossed, got %v", crossed)
	}

	// Multiple crossed
	oldDays2 := 95
	newDays2 := 58
	crossed2 := domain.DetectCrossedMilestones(&oldDays2, &newDays2)
	// Crossed both 90 and 60
	if len(crossed2) != 2 || crossed2[0] != 90 || crossed2[1] != 60 {
		t.Errorf("expected milestones [90, 60], got %v", crossed2)
	}
}

func TestCalculateNextCheck(t *testing.T) {
	now := time.Now().UTC()

	// Pending delete should have short interval (~3h)
	nextPD := domain.CalculateNextCheck(domain.StatusPendingDelete, domain.MonitorWanted, domain.PriorityNormal, nil, 0, now)
	diffPD := nextPD.Sub(now)
	if diffPD < 2*time.Hour || diffPD > 4*time.Hour {
		t.Errorf("expected pending delete interval around 3h, got %v", diffPD)
	}

	// Healthy domain (> 180 days) should have interval ~7 days
	daysExp := 200
	nextHealthy := domain.CalculateNextCheck(domain.StatusRegistered, domain.MonitorOwned, domain.PriorityNormal, &daysExp, 0, now)
	diffHealthy := nextHealthy.Sub(now)
	if diffHealthy < 6*24*time.Hour || diffHealthy > 8*24*time.Hour {
		t.Errorf("expected interval around 7 days, got %v", diffHealthy)
	}
}
