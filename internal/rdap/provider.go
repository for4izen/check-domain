package rdap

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
)

type RDAPProvider struct {
	bootstrap   *BootstrapResolver
	httpClient  *http.Client
	rateLimiter *ratelimit.RateLimiter
}

func NewRDAPProvider(bootstrap *BootstrapResolver, httpClient *http.Client, limiter *ratelimit.RateLimiter) *RDAPProvider {
	return &RDAPProvider{
		bootstrap:   bootstrap,
		httpClient:  httpClient,
		rateLimiter: limiter,
	}
}

func (p *RDAPProvider) Name() string {
	return "RDAP"
}

func (p *RDAPProvider) Supports(tld string) bool {
	// RDAP supports all global and ccTLDs except special cases with proprietary handlers
	return true
}

func (p *RDAPProvider) Check(ctx context.Context, domainName string, tld string) (*domain.DomainResult, error) {
	start := time.Now()

	baseURL, err := p.bootstrap.GetServerURL(ctx, tld)
	if err != nil {
		return &domain.DomainResult{
			Domain:       domainName,
			TLD:          tld,
			Provider:     p.Name(),
			Status:       domain.StatusError,
			ErrorCode:    "BOOTSTRAP_ERROR",
			ErrorMessage: err.Error(),
			CheckedAt:    time.Now().UTC(),
		}, err
	}

	targetURL := baseURL
	if !strings.HasSuffix(targetURL, "/") {
		targetURL += "/"
	}
	targetURL += "domain/" + url.PathEscape(domainName)

	parsedURL, _ := url.Parse(baseURL)
	host := "rdap"
	if parsedURL != nil && parsedURL.Host != "" {
		host = parsedURL.Host
	}

	// Apply rate limiting per host (max 10 requests per 2 seconds window)
	if p.rateLimiter != nil {
		if err := p.rateLimiter.WaitIfNecessary(ctx, host, 10, 2*time.Second, 5*time.Second); err != nil {
			logging.Warn("rate limiter delay exceeded", logging.Fields{"host": host, "domain": domainName})
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")
	req.Header.Set("User-Agent", "DomainMonitor/1.0 (Go RDAP Client)")

	resp, err := p.httpClient.Do(req)
	duration := time.Since(start)

	if err != nil {
		logging.Error("RDAP HTTP request failed", logging.Fields{
			"domain":   domainName,
			"url":      targetURL,
			"duration": duration.Milliseconds(),
			"error":    err.Error(),
		})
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
			ErrorMessage: "Server returned 429 Too Many Requests",
			ResponseTime: duration,
			CheckedAt:    time.Now().UTC(),
		}, fmt.Errorf("rate limited by RDAP server: %s", host)
	}

	if resp.StatusCode >= 500 {
		return &domain.DomainResult{
			Domain:       domainName,
			TLD:          tld,
			Provider:     p.Name(),
			Status:       domain.StatusError,
			HTTPStatus:   resp.StatusCode,
			ErrorCode:    "SERVER_ERROR",
			ErrorMessage: fmt.Sprintf("Server returned %d", resp.StatusCode),
			ResponseTime: duration,
			CheckedAt:    time.Now().UTC(),
		}, fmt.Errorf("server error from RDAP server: %d", resp.StatusCode)
	}

	result := ParseRDAPResponse(domainName, tld, body, resp.StatusCode, duration)
	return result, nil
}
