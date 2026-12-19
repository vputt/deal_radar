// Package domain содержит модели и бизнес-правила Deal Radar
package domain

import (
	"fmt"
	"strings"
)

// Money хранит сумму в минимальных единицах валюты.
type Money struct {
	AmountMinor int64  `json:"amountMinor"` // сумма в минимальных единицах валюты
	Currency    string `json:"currency"`    // код валюты
}

// Validate проверяет сумму и валюту, не изменяя значение
func (m Money) Validate() error {
	if m.AmountMinor < 0 {
		return fmt.Errorf("AmountMinor must not be negative: %d", m.AmountMinor)
	}
	trimmed := strings.TrimSpace(m.Currency)
	if trimmed == "" {
		return fmt.Errorf("invalid Currency: empty or whitespace")
	}
	if trimmed != m.Currency {
		return fmt.Errorf("invalid Currency: leading or trailing whitespace: %q", m.Currency)
	}
	return nil
}
