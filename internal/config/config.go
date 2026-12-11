// Package config decodes and validates Deal Radar configuration.
package config

import (
	"dealradar/internal/domain"
	"dealradar/internal/httpclient"
	"fmt"
	"time"
)

// Config contains validated settings and product/provider definitions.
type Config struct {
	Timeout    time.Duration
	RetryCount int
	Products   []domain.Product
	Providers  []ProviderConfig
}

// ProviderConfig identifies a provider, its response adapter, and its endpoint.
type ProviderConfig struct {
	ID       string
	Adapter  string
	Endpoint httpclient.Endpoint
}

// Product finds a configured product by ID.
func (c Config) Product(id string) (domain.Product, error) {
	for _, product := range c.Products {
		if product.ID == id {
			return product, nil
		}
	}
	return domain.Product{}, fmt.Errorf("unknown product: %q", id)
}
