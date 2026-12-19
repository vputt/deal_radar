package domain

import (
	"fmt"
	"strings"
)

// Offer is a provider's normalized product offer.
type Offer struct {
	ProductID    string `json:"productId"`
	ProviderID   string `json:"providerId"`
	Title        string `json:"title"`
	Price        Money  `json:"price"`
	URL          string `json:"url"`
	Available    bool   `json:"available"`
	DeliveryDays int    `json:"deliveryDays"`
}

// Validate checks the offer's required fields and value ranges.
func (o Offer) Validate() error {
	if o.ProductID == "" || strings.TrimSpace(o.ProductID) != o.ProductID {
		return fmt.Errorf("invalid ProductID: %q", o.ProductID)
	}

	if o.ProviderID == "" || strings.TrimSpace(o.ProviderID) != o.ProviderID {
		return fmt.Errorf("invalid ProviderID: %q", o.ProviderID)
	}

	if strings.TrimSpace(o.Title) == "" {
		return fmt.Errorf("invalid Title: empty or whitespace")
	}

	if err := o.Price.Validate(); err != nil {
		return fmt.Errorf("invalid Price: %w", err)
	}

	if strings.TrimSpace(o.URL) == "" {
		return fmt.Errorf("URL must not be empty or whitespace")
	}

	if o.DeliveryDays < 0 {
		return fmt.Errorf("DeliveryDays must not be negative: %d", o.DeliveryDays)
	}

	return nil
}
