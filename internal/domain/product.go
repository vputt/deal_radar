package domain

import (
	"fmt"
	"strings"
)

// Product describes a product to check against provider offers.
type Product struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	Currency         string `json:"currency"`
	TargetPriceMinor *int64 `json:"targetPriceMinor,omitempty"` // необязательная целевая цена
}

// Validate checks the product's required fields and optional target price.
func (p Product) Validate() error {
	if p.ID == "" || strings.TrimSpace(p.ID) != p.ID {
		return fmt.Errorf("invalid ID: %q", p.ID)
	}

	if strings.TrimSpace(p.Title) == "" {
		return fmt.Errorf("invalid Title: empty or whitespace")
	}

	if p.Currency == "" || strings.TrimSpace(p.Currency) != p.Currency {
		return fmt.Errorf("invalid Currency: %q", p.Currency)
	}

	if p.TargetPriceMinor != nil && *p.TargetPriceMinor < 0 {
		return fmt.Errorf("TargetPriceMinor must not be negative: %d", *p.TargetPriceMinor)
	}

	return nil
}
