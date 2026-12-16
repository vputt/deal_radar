package domain

import (
	"slices"
	"testing"
)

func TestSelectBest(t *testing.T) {
	product := Product{ID: "item-1", Title: "Item", Currency: "RUB"}
	offer := func(provider string, price int64, days int) Offer {
		return Offer{
			ProductID: product.ID, ProviderID: provider, Title: "Item",
			Price: Money{AmountMinor: price, Currency: product.Currency},
			URL:   "https://example.test/item", Available: true, DeliveryDays: days,
		}
	}
	cheap := offer("b", 500, 3)
	expensive := offer("a", 700, 1)
	fast := offer("b", 500, 1)
	lexical := offer("a", 500, 1)
	unavailable := offer("c", 100, 1)
	unavailable.Available = false
	foreign := offer("c", 100, 1)
	foreign.Price.Currency = "USD"
	wrongProduct := cheap
	wrongProduct.ProductID = "other"
	invalid := cheap
	invalid.Price.AmountMinor = -1
	smallerURL := cheap
	smallerURL.URL = "https://example.test/a"
	smallerTitle := cheap
	smallerTitle.Title = "A Item"

	for _, tc := range []struct {
		name    string
		product Product
		offers  []Offer
		want    *Offer
		wantErr bool
	}{
		{name: "empty", product: product},
		{name: "single", product: product, offers: []Offer{cheap}, want: &cheap},
		{name: "price", product: product, offers: []Offer{expensive, cheap}, want: &cheap},
		{name: "delivery", product: product, offers: []Offer{cheap, fast}, want: &fast},
		{name: "provider ID", product: product, offers: []Offer{fast, lexical}, want: &lexical},
		{name: "reversed order", product: product, offers: []Offer{lexical, fast}, want: &lexical},
		{name: "unavailable", product: product, offers: []Offer{unavailable, cheap}, want: &cheap},
		{name: "foreign currency", product: product, offers: []Offer{foreign, cheap}, want: &cheap},
		{name: "no match", product: product, offers: []Offer{unavailable, foreign}},
		{name: "URL tie", product: product, offers: []Offer{cheap, smallerURL}, want: &smallerURL},
		{name: "title tie", product: product, offers: []Offer{cheap, smallerTitle}, want: &smallerTitle},
		{name: "invalid product", product: Product{}, offers: []Offer{cheap}, wantErr: true},
		{name: "invalid offer", product: product, offers: []Offer{cheap, invalid}, wantErr: true},
		{name: "wrong product", product: product, offers: []Offer{cheap, wrongProduct}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := slices.Clone(tc.offers)
			got, err := SelectBest(tc.product, tc.offers)
			if (err != nil) != tc.wantErr {
				t.Fatalf("SelectBest() error = %v, wantErr = %t", err, tc.wantErr)
			}
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("SelectBest() = %+v, want %+v", got, tc.want)
			}
			if !slices.Equal(tc.offers, before) {
				t.Fatal("SelectBest modified input")
			}
		})
	}
}

func TestSelectBestResultDoesNotAliasInput(t *testing.T) {
	product := Product{ID: "item-1", Title: "Item", Currency: "RUB"}
	offers := []Offer{{ProductID: product.ID, ProviderID: "a", Title: "Item", Price: Money{AmountMinor: 1, Currency: "RUB"}, URL: "https://example.test", Available: true}}
	best, err := SelectBest(product, offers)
	if err != nil || best == nil {
		t.Fatalf("best=%+v err=%v", best, err)
	}
	best.Title = "changed"
	if offers[0].Title != "Item" {
		t.Fatal("result aliases input")
	}
}
