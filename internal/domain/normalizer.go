package domain

import (
	"errors"
	"net"
	"regexp"
	"strings"

	"golang.org/x/net/idna"
)

var (
	ErrEmptyDomain        = errors.New("domain name cannot be empty")
	ErrInvalidDomainName  = errors.New("invalid domain name format")
	ErrIPNotAllowed       = errors.New("IP addresses are not allowed as domains")
	ErrLocalhostNotAllowed = errors.New("localhost and internal addresses are not allowed")
	ErrInvalidTLD         = errors.New("invalid or missing top-level domain (TLD)")
)

var (
	urlSchemePrefixRegex = regexp.MustCompile(`^(?i)[a-z0-9+-.]+://`)
	validLabelRegex      = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

// NormalizedDomain contains parsed and validated domain metadata
type NormalizedDomain struct {
	Original   string
	Normalized string // Lowercase ASCII (punycode if IDN)
	Unicode    string // UTF-8 representation
	TLD        string // Lowercase TLD (e.g., "com", "com.br", "pro")
}

// NormalizeDomain sanitizes, validates, converts IDN/Punycode, and extracts TLD
func NormalizeDomain(raw string) (*NormalizedDomain, error) {
	d := strings.TrimSpace(raw)
	if d == "" {
		return nil, ErrEmptyDomain
	}

	// Strip URL schemes (e.g. http://, https://, ftp://)
	d = urlSchemePrefixRegex.ReplaceAllString(d, "")

	// Strip path, port, query params, hash if user pasted a URL
	if idx := strings.IndexAny(d, "/:?#"); idx != -1 {
		d = d[:idx]
	}

	d = strings.TrimSuffix(d, ".")
	d = strings.ToLower(d)

	if d == "" {
		return nil, ErrEmptyDomain
	}

	// Reject IP addresses (IPv4 & IPv6)
	if net.ParseIP(d) != nil {
		return nil, ErrIPNotAllowed
	}

	// Reject localhost and single-label internal hosts
	if d == "localhost" || strings.HasSuffix(d, ".localhost") || strings.HasSuffix(d, ".local") || strings.HasSuffix(d, ".lan") {
		return nil, ErrLocalhostNotAllowed
	}

	// Convert IDN to Punycode ASCII
	asciiDomain, err := idna.ToASCII(d)
	if err != nil {
		return nil, ErrInvalidDomainName
	}

	// Convert to Unicode representation for display
	unicodeDomain, err := idna.ToUnicode(asciiDomain)
	if err != nil {
		unicodeDomain = asciiDomain
	}

	// Validate labels
	labels := strings.Split(asciiDomain, ".")
	if len(labels) < 2 {
		return nil, ErrInvalidTLD
	}

	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return nil, ErrInvalidDomainName
		}
		if !validLabelRegex.MatchString(label) {
			return nil, ErrInvalidDomainName
		}
	}

	// Extract TLD (handling multi-part ccTLDs like .com.br, .net.br, .org.uk, .co.uk)
	tld := extractTLD(labels)

	return &NormalizedDomain{
		Original:   raw,
		Normalized: asciiDomain,
		Unicode:    unicodeDomain,
		TLD:        tld,
	}, nil
}

// extractTLD handles multi-part ccTLDs (.com.br, .edu.br, .co.uk, .gov.br) and normal single TLDs
func extractTLD(labels []string) string {
	n := len(labels)
	if n >= 3 {
		last := labels[n-1]
		secondLast := labels[n-2]

		// Known 2-level ccTLD extensions
		multiPartSuffixes := map[string]bool{
			"br": true, "uk": true, "au": true, "za": true, "nz": true, "jp": true, "tr": true,
		}

		if multiPartSuffixes[last] && len(secondLast) <= 4 {
			return secondLast + "." + last
		}
	}

	return labels[n-1]
}
