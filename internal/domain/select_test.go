package domain

import (
	"slices"
	"testing"
)

func TestSelectBest(t *testing.T) {
	product := Product{
		ID:       "1",
		Title:    "Test Product",
		Currency: "RUB",
	}

	makeOffer := func(providerID string, price int64, days int) Offer {
		return Offer{
			ProductID:    product.ID,
			ProviderID:   providerID,
			Title:        product.Title,
			Price:        Money{AmountMinor: price, Currency: product.Currency},
			URL:          "https://example.com/offer",
			Available:    true,
			DeliveryDays: days,
		}
	}

	cheap := makeOffer("provider-b", 500, 3)
	expensive := makeOffer("provider-a", 700, 1)
	fast := makeOffer("provider-b", 500, 1)
	lexical := makeOffer("provider-a", 500, 1)
	unavailable := makeOffer("provider-c", 100, 1)
	unavailable.Available = false
	foreignCurrency := makeOffer("provider-c", 100, 1)
	foreignCurrency.Price.Currency = "USD"
	wrongProduct := cheap
	wrongProduct.ProductID = "2"
	invalidOffer := cheap
	invalidOffer.Price.AmountMinor = -1
	invalidProduct := product
	invalidProduct.ID = ""
	smallerURL := cheap
	smallerURL.URL = "https://example.com/a"
	smallerTitle := cheap
	smallerTitle.Title = "A Product"

	tests := []struct {
		name    string
		product Product
		offers  []Offer
		want    *Offer
		wantErr bool
	}{
		{
			name:    "empty offers",
			product: product,
		},
		{
			name:    "single offer",
			product: product,
			offers:  []Offer{cheap},
			want:    &cheap,
		},
		{
			name:    "lowest price",
			product: product,
			offers:  []Offer{expensive, cheap},
			want:    &cheap,
		},
		{
			name:    "shortest delivery on equal price",
			product: product,
			offers:  []Offer{cheap, fast},
			want:    &fast,
		},
		{
			name:    "smallest provider ID on equal price and delivery",
			product: product,
			offers:  []Offer{fast, lexical},
			want:    &lexical,
		},
		{
			name:    "reversed order",
			product: product,
			offers:  []Offer{lexical, fast},
			want:    &lexical,
		},
		{
			name:    "ignore unavailable offer",
			product: product,
			offers:  []Offer{unavailable, cheap},
			want:    &cheap,
		},
		{
			name:    "ignore different currency",
			product: product,
			offers:  []Offer{foreignCurrency, cheap},
			want:    &cheap,
		},
		{
			name:    "no matching offers",
			product: product,
			offers:  []Offer{unavailable, foreignCurrency},
		},
		{
			name:    "equal provider with different URLs",
			product: product,
			offers:  []Offer{cheap, smallerURL},
			want:    &smallerURL,
		},
		{
			name:    "equal provider and URL with different titles",
			product: product,
			offers:  []Offer{cheap, smallerTitle},
			want:    &smallerTitle,
		},
		{
			name:    "invalid product",
			product: invalidProduct,
			offers:  []Offer{cheap},
			wantErr: true,
		},
		{
			name:    "invalid offer",
			product: product,
			offers:  []Offer{cheap, invalidOffer},
			wantErr: true,
		},
		{
			name:    "wrong product ID",
			product: product,
			offers:  []Offer{cheap, wrongProduct},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			offers := slices.Clone(tt.offers)
			before := slices.Clone(offers)

			got, err := SelectBest(tt.product, offers)

			if !slices.Equal(offers, before) {
				t.Error("SelectBest modified input offers")
			}

			if (err != nil) != tt.wantErr {
				t.Fatalf("SelectBest() error = %v, wantErr = %v",
					err, tt.wantErr)
			}

			if tt.want == nil {
				if got != nil {
					t.Errorf("expected nil offer, got %+v", got)
				}
				return
			}

			if got == nil || *got != *tt.want {
				t.Fatalf("SelectBest() = %+v, want %+v",
					got, tt.want)
			}
			got.Title += " modified"

			if !slices.Equal(offers, before) {
				t.Error("modifying the result changed input offers")
			}
		})
	}
}
