package config

import (
	"dealradar/internal/domain"
	"dealradar/internal/httpclient"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"time"
)

type configDTO struct {
	TimeoutMs  *int64        `json:"timeoutMs"`
	RetryCount *int          `json:"retryCount"`
	Products   []productDTO  `json:"products"`
	Providers  []providerDTO `json:"providers"`
}

type productDTO struct {
	ID               string          `json:"id"`
	Title            string          `json:"title"`
	Currency         string          `json:"currency"`
	TargetPriceMinor json.RawMessage `json:"targetPriceMinor"`
}

type providerDTO struct {
	ID      string          `json:"id"`
	URL     string          `json:"url"`
	Adapter json.RawMessage `json:"adapter"`
}

// Decode reads one JSON configuration and validates all its entries.
func Decode(r io.Reader) (Config, error) {
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()

	var dto configDTO
	if err := decoder.Decode(&dto); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return Config{}, fmt.Errorf("config must contain exactly one JSON value")
		}
		return Config{}, fmt.Errorf("read end of config: %w", err)
	}

	if dto.TimeoutMs == nil || *dto.TimeoutMs <= 0 {
		return Config{}, fmt.Errorf("timeoutMs must be a positive integer")
	}
	if *dto.TimeoutMs > math.MaxInt64/int64(time.Millisecond) {
		return Config{}, fmt.Errorf("timeoutMs is too large")
	}
	if dto.RetryCount == nil || *dto.RetryCount < 0 {
		return Config{}, fmt.Errorf("retryCount must be a non-negative integer")
	}
	if *dto.RetryCount == math.MaxInt {
		return Config{}, fmt.Errorf("retryCount is too large")
	}
	if len(dto.Products) == 0 || len(dto.Providers) == 0 {
		return Config{}, fmt.Errorf("products and providers must not be empty")
	}

	cfg := Config{
		Timeout:    time.Duration(*dto.TimeoutMs) * time.Millisecond,
		RetryCount: *dto.RetryCount,
		Products:   make([]domain.Product, 0, len(dto.Products)),
		Providers:  make([]ProviderConfig, 0, len(dto.Providers)),
	}

	productIDs := make(map[string]struct{}, len(dto.Products))
	for i, raw := range dto.Products {
		product, err := decodeProduct(raw)
		if err != nil {
			return Config{}, fmt.Errorf("products[%d]: %w", i, err)
		}
		if _, exists := productIDs[product.ID]; exists {
			return Config{}, fmt.Errorf("duplicate product ID: %q", product.ID)
		}
		productIDs[product.ID] = struct{}{}
		cfg.Products = append(cfg.Products, product)
	}

	providerIDs := make(map[string]struct{}, len(dto.Providers))
	for i, raw := range dto.Providers {
		provider, err := decodeProvider(raw)
		if err != nil {
			return Config{}, fmt.Errorf("providers[%d]: %w", i, err)
		}
		if _, exists := providerIDs[provider.ID]; exists {
			return Config{}, fmt.Errorf("duplicate provider ID: %q", provider.ID)
		}
		providerIDs[provider.ID] = struct{}{}
		cfg.Providers = append(cfg.Providers, provider)
	}

	return cfg, nil
}

func decodeProduct(raw productDTO) (domain.Product, error) {
	var target *int64
	if raw.TargetPriceMinor != nil {
		if err := json.Unmarshal(raw.TargetPriceMinor, &target); err != nil {
			return domain.Product{}, fmt.Errorf("targetPriceMinor: %w", err)
		}
		if target == nil {
			return domain.Product{}, fmt.Errorf("targetPriceMinor must not be null")
		}
	}

	product := domain.Product{
		ID:               raw.ID,
		Title:            raw.Title,
		Currency:         raw.Currency,
		TargetPriceMinor: target,
	}
	if err := product.Validate(); err != nil {
		return domain.Product{}, err
	}
	if product.ID == "." || product.ID == ".." {
		return domain.Product{}, fmt.Errorf("invalid product ID for URL path: %q", product.ID)
	}
	return product, nil
}

func decodeProvider(raw providerDTO) (ProviderConfig, error) {
	if strings.TrimSpace(raw.ID) == "" || strings.TrimSpace(raw.ID) != raw.ID {
		return ProviderConfig{}, fmt.Errorf("invalid provider ID: %q", raw.ID)
	}

	var adapter string
	if raw.Adapter == nil {
		switch raw.ID {
		case "provider-a":
			adapter = "a"
		case "provider-b":
			adapter = "b"
		case "provider-c":
			adapter = "c"
		case "provider-d":
			adapter = "d"
		}
	} else if err := json.Unmarshal(raw.Adapter, &adapter); err != nil {
		return ProviderConfig{}, fmt.Errorf("adapter: %w", err)
	}
	if adapter != "a" && adapter != "b" && adapter != "c" && adapter != "d" {
		return ProviderConfig{}, fmt.Errorf("unknown or missing adapter for provider %q: %q", raw.ID, adapter)
	}

	endpoint, err := httpclient.ParseEndpoint(raw.URL)
	if err != nil {
		return ProviderConfig{}, fmt.Errorf("provider %q URL: %w", raw.ID, err)
	}

	return ProviderConfig{
		ID:       raw.ID,
		Adapter:  adapter,
		Endpoint: endpoint,
	}, nil
}
