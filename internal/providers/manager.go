package providers

import (
	"context"
	"fmt"

	"domain-monitor/internal/domain"
)

// ProviderManager routes domain checks to the best provider based on TLD
type ProviderManager struct {
	providers []Provider
}

func NewProviderManager(providers ...Provider) *ProviderManager {
	return &ProviderManager{
		providers: providers,
	}
}

// Check routes the check to the first provider that supports the TLD
func (m *ProviderManager) Check(ctx context.Context, domainName string, tld string) (*domain.DomainResult, error) {
	for _, p := range m.providers {
		if p.Supports(tld) {
			return p.Check(ctx, domainName, tld)
		}
	}

	return nil, fmt.Errorf("no provider found supporting TLD: %s", tld)
}
