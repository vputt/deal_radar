package domain

import (
	"fmt"
	"strings"
)

type Product struct {
	ID               string
	Title            string
	Currency         string
	TargetPriceMinor *int64 // необязательная целевая цена
}

func (p Product) Validate() error {
	if p.ID == "" || strings.TrimSpace(p.ID) != p.ID {
		return fmt.Errorf("invalid ID: %q", p.ID)
	}

	if strings.TrimSpace(p.Title) == "" {
		return fmt.Errorf("Title must not be empty or whitespace")
	}

	if p.Currency == "" || strings.TrimSpace(p.Currency) != p.Currency {
		return fmt.Errorf("invalid Currency: %q", p.Currency)
	}

	if p.TargetPriceMinor != nil && *p.TargetPriceMinor < 0 {
		return fmt.Errorf("TargetPriceMinor must not be negative: %d", *p.TargetPriceMinor)
	}

	return nil
}
