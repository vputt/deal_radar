package domain

import (
	"errors"
	"math"
	"testing"
)

func TestOfferValidate(t *testing.T) {
	validOffer := Offer{
		ProductID:    "1",
		ProviderID:   "2",
		Title:        "Test Offer",
		Price:        Money{AmountMinor: 749000, Currency: "RUB"},
		URL:          "https://example.com/offer/1",
		Available:    true,
		DeliveryDays: 2,
	}

	tests := []struct {
		name        string
		modify      func(*Offer)
		wantErr     bool
		wantWrapped bool
	}{
		// Valid offers
		{name: "valid offer"},
		{
			name:   "zero price",
			modify: func(o *Offer) { o.Price.AmountMinor = 0 },
		},
		{
			name:   "max price",
			modify: func(o *Offer) { o.Price.AmountMinor = math.MaxInt64 },
		},
		{
			name:   "unavailable offer",
			modify: func(o *Offer) { o.Available = false },
		},
		{
			name:   "zero delivery days",
			modify: func(o *Offer) { o.DeliveryDays = 0 },
		},

		// ProductID
		{
			name:    "empty product ID",
			modify:  func(o *Offer) { o.ProductID = "" },
			wantErr: true,
		},
		{
			name:    "whitespace product ID",
			modify:  func(o *Offer) { o.ProductID = " " },
			wantErr: true,
		},
		{
			name:    "product ID with leading space",
			modify:  func(o *Offer) { o.ProductID = " 1" },
			wantErr: true,
		},
		{
			name:    "product ID with trailing space",
			modify:  func(o *Offer) { o.ProductID = "1 " },
			wantErr: true,
		},

		// ProviderID
		{
			name:    "empty provider ID",
			modify:  func(o *Offer) { o.ProviderID = "" },
			wantErr: true,
		},
		{
			name:    "whitespace provider ID",
			modify:  func(o *Offer) { o.ProviderID = " " },
			wantErr: true,
		},
		{
			name:    "provider ID with leading space",
			modify:  func(o *Offer) { o.ProviderID = " 2" },
			wantErr: true,
		},
		{
			name:    "provider ID with trailing space",
			modify:  func(o *Offer) { o.ProviderID = "2 " },
			wantErr: true,
		},

		// Title
		{
			name:    "empty title",
			modify:  func(o *Offer) { o.Title = "" },
			wantErr: true,
		},
		{
			name:    "whitespace title",
			modify:  func(o *Offer) { o.Title = " " },
			wantErr: true,
		},

		// URL
		{
			name:    "empty URL",
			modify:  func(o *Offer) { o.URL = "" },
			wantErr: true,
		},
		{
			name:    "whitespace URL",
			modify:  func(o *Offer) { o.URL = " " },
			wantErr: true,
		},

		// Price
		{
			name:        "negative price",
			modify:      func(o *Offer) { o.Price.AmountMinor = -1 },
			wantErr:     true,
			wantWrapped: true,
		},
		{
			name:        "empty currency",
			modify:      func(o *Offer) { o.Price.Currency = "" },
			wantErr:     true,
			wantWrapped: true,
		},
		{
			name:        "whitespace currency",
			modify:      func(o *Offer) { o.Price.Currency = " " },
			wantErr:     true,
			wantWrapped: true,
		},
		{
			name:        "currency with leading space",
			modify:      func(o *Offer) { o.Price.Currency = " RUB" },
			wantErr:     true,
			wantWrapped: true,
		},
		{
			name:        "currency with trailing space",
			modify:      func(o *Offer) { o.Price.Currency = "RUB " },
			wantErr:     true,
			wantWrapped: true,
		},

		// DeliveryDays
		{
			name:    "negative delivery days",
			modify:  func(o *Offer) { o.DeliveryDays = -1 },
			wantErr: true,
		},

		// Zero value
		{
			name:    "empty offer",
			modify:  func(o *Offer) { *o = Offer{} },
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			offer := validOffer

			if tt.modify != nil {
				tt.modify(&offer)
			}

			before := offer
			err := offer.Validate()

			if offer != before {
				t.Error("Validate() modified the offer")
			}

			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() = %v, wantErr = %v",
					err, tt.wantErr)
			}

			if tt.wantWrapped && errors.Unwrap(err) == nil {
				t.Errorf("expected wrapped price error, got %v", err)
			}
		})
	}
}
