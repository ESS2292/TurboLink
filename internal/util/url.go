package util

import (
	"crypto/sha256"
	"fmt"
	"net"
	"net/url"
	"strings"
)

func ValidateURL(input string) error {
	_, err := parseStrictURL(input)
	return err
}

func NormalizeURL(input string) (string, error) {
	parsed, err := parseStrictURL(input)
	if err != nil {
		return "", err
	}

	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	port := parsed.Port()

	switch {
	case scheme == "http" && port == "80":
		port = ""
	case scheme == "https" && port == "443":
		port = ""
	}

	if port != "" {
		host = net.JoinHostPort(host, port)
	}

	normalized := &url.URL{
		Scheme:   scheme,
		Host:     host,
		Path:     parsed.Path,
		RawPath:  parsed.RawPath,
		RawQuery: parsed.RawQuery,
	}

	return normalized.String(), nil
}

func HashNormalizedURL(normalized string) []byte {
	sum := sha256.Sum256([]byte(normalized))
	return sum[:]
}

func parseStrictURL(input string) (*url.URL, error) {
	if input == "" {
		return nil, fmt.Errorf("%w: URL is required", ErrInvalidInput)
	}
	if strings.TrimSpace(input) != input {
		return nil, fmt.Errorf("%w: URL must not contain surrounding whitespace", ErrInvalidInput)
	}

	parsed, err := url.ParseRequestURI(input)
	if err != nil {
		return nil, fmt.Errorf("%w: malformed URL", ErrInvalidInput)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("%w: only http and https URLs are allowed", ErrInvalidInput)
	}
	if parsed.Host == "" || parsed.Hostname() == "" {
		return nil, fmt.Errorf("%w: URL host is required", ErrInvalidInput)
	}
	if parsed.Fragment != "" {
		return nil, fmt.Errorf("%w: fragments are not allowed", ErrInvalidInput)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("%w: user info is not allowed", ErrInvalidInput)
	}
	if parsed.Opaque != "" {
		return nil, fmt.Errorf("%w: opaque URLs are not allowed", ErrInvalidInput)
	}
	if parsed.Port() != "" {
		port := parsed.Port()
		if _, err := net.LookupPort("tcp", port); err != nil {
			return nil, fmt.Errorf("%w: invalid port", ErrInvalidInput)
		}
	}

	return parsed, nil
}
