package provider

import (
	"fmt"

	"dealradar/internal/domain"
)

type offerC struct {
	ProductID     string `json:"product_id"`
	ProviderID    string `json:"provider_id"`
	Title         string `json:"title"`
	PriceRUBMinor *int64 `json:"price_rub_minor"`
	InStock       *bool  `json:"in_stock"`
	DeliveryDays  *int   `json:"delivery_days"`
	Deeplink      string `json:"deeplink"`
}

type responseC struct {
	Offers *[]offerC `json:"offers"`
}

// DecodeC преобразует ответ Provider C в доменные предложения
func DecodeC(body []byte, productID, providerID string) ([]domain.Offer, error) {
	var response *responseC
	if err := decodeJSON(body, &response); err != nil {
		return nil, fmt.Errorf("decode Provider C response: %w", err)
	}
	if response == nil || response.Offers == nil {
		return nil, fmt.Errorf("provider C response misses offers")
	}

	offers := make([]domain.Offer, 0, len(*response.Offers))
	for i, item := range *response.Offers {
		if item.PriceRUBMinor == nil || item.InStock == nil || item.DeliveryDays == nil {
			return nil, fmt.Errorf("provider C offers[%d] misses price, in_stock or delivery_days", i)
		}
		if item.ProductID != productID || item.ProviderID != providerID {
			return nil, fmt.Errorf("provider C offers[%d] has unexpected product_id or provider_id", i)
		}
		offer := domain.Offer{
			ProductID:    item.ProductID,
			ProviderID:   item.ProviderID,
			Title:        item.Title,
			Price:        domain.Money{AmountMinor: *item.PriceRUBMinor, Currency: "RUB"},
			URL:          item.Deeplink,
			Available:    *item.InStock,
			DeliveryDays: *item.DeliveryDays,
		}
		if err := offer.Validate(); err != nil {
			return nil, fmt.Errorf("invalid Provider C offers[%d]: %w", i, err)
		}
		offers = append(offers, offer)
	}
	return offers, nil
}
