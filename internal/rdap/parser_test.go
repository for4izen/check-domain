package rdap_test

import (
	"testing"
	"time"

	"domain-monitor/internal/domain"
	"domain-monitor/internal/rdap"
)

func TestParseRDAPResponse_Registered(t *testing.T) {
	jsonSample := `{
		"handle": "23091823_DOMAIN_PRO-VRSN",
		"ldhName": "jaoaoa.pro",
		"status": [
			"client transfer prohibited",
			"server transfer prohibited"
		],
		"entities": [
			{
				"roles": ["registrar"],
				"vcardArray": [
					"vcard",
					[
						["version", {}, "text", "4.0"],
						["fn", {}, "text", "Namecheap, Inc."]
					]
				]
			}
		],
		"events": [
			{
				"eventAction": "registration",
				"eventDate": "2023-09-17T14:32:00Z"
			},
			{
				"eventAction": "expiration",
				"eventDate": "2026-09-17T14:32:00Z"
			}
		],
		"nameservers": [
			{"ldhName": "dns1.registrar-servers.com"},
			{"ldhName": "dns2.registrar-servers.com"}
		]
	}`

	result := rdap.ParseRDAPResponse("jaoaoa.pro", "pro", []byte(jsonSample), 200, 150*time.Millisecond)

	if result.Status != domain.StatusRegistered && result.Status != domain.StatusExpiring {
		t.Errorf("expected registered/expiring status, got %v", result.Status)
	}

	if result.Registered == nil || !*result.Registered {
		t.Errorf("expected registered=true")
	}

	if result.Available == nil || *result.Available {
		t.Errorf("expected available=false")
	}

	if result.Registrar != "Namecheap, Inc." {
		t.Errorf("expected registrar 'Namecheap, Inc.', got %q", result.Registrar)
	}

	if len(result.Nameservers) != 2 {
		t.Errorf("expected 2 nameservers, got %d", len(result.Nameservers))
	}
}

func TestParseRDAPResponse_Available404(t *testing.T) {
	result := rdap.ParseRDAPResponse("disponivelagora.pro", "pro", []byte("Not Found"), 404, 100*time.Millisecond)

	if result.Status != domain.StatusAvailable {
		t.Errorf("expected status AVAILABLE, got %v", result.Status)
	}

	if result.Available == nil || !*result.Available {
		t.Errorf("expected available=true")
	}

	if result.Registered == nil || *result.Registered {
		t.Errorf("expected registered=false")
	}
}

func TestParseRDAPResponse_ServerError503(t *testing.T) {
	result := rdap.ParseRDAPResponse("site.com", "com", []byte("Service Unavailable"), 503, 50*time.Millisecond)

	if result.Status != domain.StatusError {
		t.Errorf("expected status ERROR on 503, got %v", result.Status)
	}

	if result.Available != nil && *result.Available {
		t.Errorf("critical error: 503 MUST NEVER result in available=true")
	}
}
