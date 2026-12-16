package domain

import (
	"errors"
	"testing"
)

func TestOfferValidate(t *testing.T) {
	valid := Offer{
		ProductID: "item-1", ProviderID: "provider-a", Title: "Item",
		Price: Money{AmountMinor: 100, Currency: "RUB"},
		URL:   "https://example.test/item", Available: true, DeliveryDays: 2,
	}
	for _, tc := range []struct {
		name    string
		change  func(*Offer)
		wantErr bool
		price   bool
	}{
		{name: "valid"},
		{name: "zero delivery", change: func(o *Offer) { o.DeliveryDays = 0 }},
		{name: "empty product ID", change: func(o *Offer) { o.ProductID = "" }, wantErr: true},
		{name: "spaced product ID", change: func(o *Offer) { o.ProductID = " item-1" }, wantErr: true},
		{name: "empty provider ID", change: func(o *Offer) { o.ProviderID = "" }, wantErr: true},
		{name: "spaced provider ID", change: func(o *Offer) { o.ProviderID = "provider-a " }, wantErr: true},
		{name: "blank title", change: func(o *Offer) { o.Title = " " }, wantErr: true},
		{name: "blank URL", change: func(o *Offer) { o.URL = " " }, wantErr: true},
		{name: "negative price", change: func(o *Offer) { o.Price.AmountMinor = -1 }, wantErr: true, price: true},
		{name: "negative delivery", change: func(o *Offer) { o.DeliveryDays = -1 }, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			offer := valid
			if tc.change != nil {
				tc.change(&offer)
			}
			err := offer.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, wantErr = %t", err, tc.wantErr)
			}
			if tc.price && errors.Unwrap(err) == nil {
				t.Fatalf("price error was not wrapped: %v", err)
			}
		})
	}
}
