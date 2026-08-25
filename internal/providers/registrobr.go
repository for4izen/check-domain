package providers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"domain-monitor/internal/domain"
	"domain-monitor/internal/logging"
	"domain-monitor/internal/ratelimit"
	"domain-monitor/internal/rdap"
)

// RegistroBRProvider interacts with Registro.br RDAP API for Brazilian domains (.br, .com.br, etc.)
type RegistroBRProvider struct {
	httpClient  *http.Client
	rateLimiter *ratelimit.RateLimiter
}

func NewRegistroBRProvider(httpClient *http.Client, limiter *ratelimit.RateLimiter) *RegistroBRProvider {
	return &RegistroBRProvider{
		httpClient:  httpClient,
		rateLimiter: limiter,
	}
}

func (p *RegistroBRProvider) Name() string {
	return "RegistroBR"
}

func (p *RegistroBRProvider) Supports(tld string) bool {
	clean := strings.ToLower(strings.TrimPrefix(tld, "."))
	return clean == "br" || strings.HasSuffix(clean, ".br")
}

func (p *RegistroBRProvider) Check(ctx context.Context, domainName string, tld string) (*domain.DomainResult, error) {
	start := time.Now()
	targetURL := "https://rdap.registro.br/domain/" + url.PathEscape(domainName)

	if p.rateLimiter != nil {
		if err := p.rateLimiter.WaitIfNecessary(ctx, "rdap.registro.br", 10, 2*time.Second, 5*time.Second); err != nil {
			logging.Warn("registro.br rate limiter wait timed out", logging.Fields{"domain": domainName})
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")
	req.Header.Set("User-Agent", "DomainMonitor/1.0 (RegistroBR Provider)")

	resp, err := p.httpClient.Do(req)
	duration := time.Since(start)

	if err != nil {
		return &domain.DomainResult{
			Domain:       domainName,
			TLD:          tld,
			Provider:     p.Name(),
			Status:       domain.StatusError,
			ErrorCode:    "CONNECTION_FAILED",
			ErrorMessage: err.Error(),
			ResponseTime: duration,
			CheckedAt:    time.Now().UTC(),
		}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return &domain.DomainResult{
			Domain:       domainName,
			TLD:          tld,
			Provider:     p.Name(),
			Status:       domain.StatusError,
			HTTPStatus:   resp.StatusCode,
			ErrorCode:    "READ_ERROR",
			ErrorMessage: err.Error(),
			ResponseTime: duration,
			CheckedAt:    time.Now().UTC(),
		}, err
	}

	if resp.StatusCode == http.StatusTooManyRequests {
		return &domain.DomainResult{
			Domain:       domainName,
			TLD:          tld,
			Provider:     p.Name(),
			Status:       domain.StatusError,
			HTTPStatus:   resp.StatusCode,
			ErrorCode:    "RATE_LIMITED",
			ErrorMessage: "Registro.br returned 429 Too Many Requests",
			ResponseTime: duration,
			CheckedAt:    time.Now().UTC(),
		}, fmt.Errorf("rate limited by Registro.br")
	}

	if resp.StatusCode >= 500 {
		return &domain.DomainResult{
			Domain:       domainName,
			TLD:          tld,
			Provider:     p.Name(),
			Status:       domain.StatusError,
			HTTPStatus:   resp.StatusCode,
			ErrorCode:    "SERVER_ERROR",
			ErrorMessage: fmt.Sprintf("Registro.br returned %d", resp.StatusCode),
			ResponseTime: duration,
			CheckedAt:    time.Now().UTC(),
		}, fmt.Errorf("server error from Registro.br: %d", resp.StatusCode)
	}

	// Parse using standard RDAP parser
	result := rdap.ParseRDAPResponse(domainName, tld, body, resp.StatusCode, duration)
	result.Provider = p.Name()
	return result, nil
}
