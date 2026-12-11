package domain

import (
	"math"
	"strings"
	"testing"
)

func TestMoneyValidate(t *testing.T) {
	tests := []struct {
		name      string
		money     Money
		wantField string
	}{
		{name: "zero price", money: Money{AmountMinor: 0, Currency: "RUB"}},
		{name: "positive price", money: Money{AmountMinor: 749000, Currency: "RUB"}},
		{name: "maximum price", money: Money{AmountMinor: math.MaxInt64, Currency: "RUB"}},
		{name: "another currency", money: Money{AmountMinor: 99, Currency: "USD"}},
		{name: "custom currency", money: Money{AmountMinor: 99, Currency: "CUSTOM"}},
		{name: "negative price", money: Money{AmountMinor: -1, Currency: "RUB"}, wantField: "AmountMinor"},
		{name: "empty currency", money: Money{AmountMinor: 99}, wantField: "Currency"},
		{name: "blank currency", money: Money{AmountMinor: 99, Currency: "   "}, wantField: "Currency"},
		{name: "leading space", money: Money{AmountMinor: 99, Currency: " RUB"}, wantField: "Currency"},
		{name: "trailing space", money: Money{AmountMinor: 99, Currency: "RUB "}, wantField: "Currency"},
		{name: "leading tab", money: Money{AmountMinor: 99, Currency: "\tRUB"}, wantField: "Currency"},
		{name: "trailing newline", money: Money{AmountMinor: 99, Currency: "RUB\n"}, wantField: "Currency"},
		{name: "unicode space", money: Money{AmountMinor: 99, Currency: "\u00a0RUB"}, wantField: "Currency"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := tt.money
			err := tt.money.Validate()
			if tt.money != before {
				t.Errorf("Validate changed Money: got %+v, want %+v", tt.money, before)
			}
			if tt.wantField == "" {
				if err != nil {
					t.Fatalf("Validate() returned unexpected error: %v", err)
				}
				return
			}

			if err == nil {
				t.Fatalf("Validate() returned nil, want error for %s", tt.wantField)
			}
			if !strings.Contains(err.Error(), tt.wantField) {
				t.Errorf("error %q does not mention %s", err.Error(), tt.wantField)
			}
		})
	}
}
