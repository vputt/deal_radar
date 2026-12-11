// Package httpclient prepares provider URLs and performs HTTP requests.
package httpclient

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
)

const productMarker = "{productId}"

// Endpoint stores a validated URL template with a product ID path segment.
type Endpoint struct {
	base url.URL
}

// ParseEndpoint validates a provider URL template without making a request.
func ParseEndpoint(raw string) (Endpoint, error) {
	if strings.Count(raw, productMarker) != 1 {
		return Endpoint{}, fmt.Errorf(
			"URL must contain exactly one %s", productMarker,
		)
	}

	marker := url.PathEscape(productMarker)
	u, err := url.Parse(strings.Replace(raw, productMarker, marker, 1))
	if err != nil {
		return Endpoint{}, fmt.Errorf("parse provider URL: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return Endpoint{}, fmt.Errorf("provider URL must use HTTP or HTTPS and have a host")
	}
	if u.User != nil || strings.Contains(raw, "#") {
		return Endpoint{}, fmt.Errorf("credentials and fragments are not allowed")
	}
	// url.Parse can discard RawPath when the URL mixes encoded slashes and
	// unescaped Unicode. Normalize its escapes before replacing the product ID.
	if u.RawPath != "" && u.RawPath != u.EscapedPath() {
		rawPath := url.URL{Path: u.RawPath}
		u.RawPath = strings.ReplaceAll(rawPath.EscapedPath(), "%25", "%")
	}
	if strings.Count(u.Path, productMarker) != 1 ||
		!slices.Contains(strings.Split(u.EscapedPath(), "/"), marker) {
		return Endpoint{}, fmt.Errorf(
			"%s must be a separate path segment", productMarker,
		)
	}

	return Endpoint{base: *u}, nil
}

// URL substitutes one escaped product ID into the template.
func (e Endpoint) URL(productID string) (string, error) {
	if e.base.Host == "" {
		return "", fmt.Errorf("uninitialized endpoint")
	}

	if productID == "" || strings.TrimSpace(productID) != productID ||
		productID == "." || productID == ".." {
		return "", fmt.Errorf("invalid product ID: %q", productID)
	}

	u := e.base

	u.RawPath = strings.Replace(
		u.EscapedPath(),
		url.PathEscape(productMarker),
		url.PathEscape(productID),
		1,
	)

	u.Path = strings.Replace(u.Path, productMarker, productID, 1)

	return u.String(), nil
}
