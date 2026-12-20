// Package httpclient формирует адреса провайдеров и выполняет HTTP-запросы
package httpclient

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const productMarker = "{productId}"

// Endpoint хранит проверенный шаблон URL с отдельным сегментом для ID товара
type Endpoint struct {
	base url.URL
}

// ValidPort проверяет порт назначения, если он указан явно
func ValidPort(u *url.URL) bool {
	if u.Port() == "" {
		return !strings.HasSuffix(u.Host, ":")
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	return err == nil && port > 0
}

// ParseEndpoint проверяет шаблон URL провайдера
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
	if !ValidPort(u) {
		return Endpoint{}, fmt.Errorf("provider port must be between 1 and 65535")
	}
	if u.User != nil || strings.Contains(raw, "#") {
		return Endpoint{}, fmt.Errorf("credentials and fragments are not allowed")
	}
	// Сохраняем закодированные слеши, если в пути также есть символы Unicode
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

// URL подставляет ID товара в шаблон с учётом экранирования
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
