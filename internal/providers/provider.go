package providers

import (
	"context"

	"domain-monitor/internal/domain"
)

// Provider defines the interface for external domain information sources
type Provider interface {
	Name() string
	Supports(tld string) bool
	Check(ctx context.Context, domainName string, tld string) (*domain.DomainResult, error)
}
