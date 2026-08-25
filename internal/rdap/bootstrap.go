package rdap

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"domain-monitor/internal/logging"
	"github.com/redis/go-redis/v9"
)

const IANABootstrapURL = "https://data.iana.org/rdap/dns.json"

type IANABootstrapResponse struct {
	Version     string        `json:"version"`
	Publication string        `json:"publication"`
	Services    [][][]string  `json:"services"`
}

// BootstrapResolver discovers and caches RDAP server endpoints per TLD
type BootstrapResolver struct {
	mu          sync.RWMutex
	cache       map[string]string // tld -> server base url
	redisClient *redis.Client
	httpClient  *http.Client
}

func NewBootstrapResolver(redisClient *redis.Client, httpClient *http.Client) *BootstrapResolver {
	b := &BootstrapResolver{
		cache:       make(map[string]string),
		redisClient: redisClient,
		httpClient:  httpClient,
	}

	// Initialize well-known static defaults
	b.loadStaticDefaults()

	return b
}

func (b *BootstrapResolver) loadStaticDefaults() {
	b.cache["com"] = "https://rdap.verisign.com/com/v1/"
	b.cache["net"] = "https://rdap.verisign.com/net/v1/"
	b.cache["org"] = "https://rdap.publicinterestregistry.org/rdap/"
	b.cache["io"] = "https://rdap.nic.io/"
	b.cache["pro"] = "https://rdap.identitydigital.services/rdap/"
	b.cache["dev"] = "https://rdap.nic.google/"
	b.cache["app"] = "https://rdap.nic.google/"
	b.cache["page"] = "https://rdap.nic.google/"
	b.cache["info"] = "https://rdap.identitydigital.services/rdap/"
	b.cache["biz"] = "https://rdap.nic.biz/"
	b.cache["me"] = "https://rdap.nic.me/"
	b.cache["br"] = "https://rdap.registro.br/"
	b.cache["com.br"] = "https://rdap.registro.br/"
	b.cache["net.br"] = "https://rdap.registro.br/"
	b.cache["org.br"] = "https://rdap.registro.br/"
}

// GetServerURL returns the base RDAP URL for a given TLD
func (b *BootstrapResolver) GetServerURL(ctx context.Context, tld string) (string, error) {
	cleanTLD := strings.ToLower(strings.TrimPrefix(tld, "."))

	// 1. Check local in-memory cache
	b.mu.RLock()
	url, found := b.cache[cleanTLD]
	b.mu.RUnlock()
	if found && url != "" {
		return url, nil
	}

	// 2. Check Redis cache
	if b.redisClient != nil {
		cachedURL, err := b.redisClient.Get(ctx, fmt.Sprintf("rdap:server:%s", cleanTLD)).Result()
		if err == nil && cachedURL != "" {
			b.mu.Lock()
			b.cache[cleanTLD] = cachedURL
			b.mu.Unlock()
			return cachedURL, nil
		}
	}

	// 3. Trigger bootstrap fetch from IANA if missing
	if err := b.RefreshBootstrap(ctx); err == nil {
		b.mu.RLock()
		url, found = b.cache[cleanTLD]
		b.mu.RUnlock()
		if found && url != "" {
			return url, nil
		}
	}

	// 4. Default fallback to ICANN bootstrap service
	fallbackURL := "https://rdap.org/"
	return fallbackURL, nil
}

// RefreshBootstrap fetches the official IANA DNS bootstrap file and updates mappings
func (b *BootstrapResolver) RefreshBootstrap(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, IANABootstrapURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "DomainMonitor/1.0 (Go RDAP Engine)")

	resp, err := b.httpClient.Do(req)
	if err != nil {
		logging.Warn("failed to fetch IANA RDAP bootstrap", logging.Fields{"error": err.Error()})
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("iana bootstrap returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var bootstrap IANABootstrapResponse
	if err := json.Unmarshal(body, &bootstrap); err != nil {
		return err
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	for _, service := range bootstrap.Services {
		if len(service) < 2 {
			continue
		}
		tlds := service[0]
		urls := service[1]
		if len(urls) == 0 {
			continue
		}

		preferredURL := urls[0]
		if !strings.HasSuffix(preferredURL, "/") {
			preferredURL += "/"
		}

		for _, t := range tlds {
			tldLower := strings.ToLower(t)
			b.cache[tldLower] = preferredURL

			if b.redisClient != nil {
				_ = b.redisClient.Set(ctx, fmt.Sprintf("rdap:server:%s", tldLower), preferredURL, 7*24*time.Hour).Err()
			}
		}
	}

	logging.Info("RDAP bootstrap cache updated", logging.Fields{
		"total_tlds": len(b.cache),
	})

	return nil
}
