package provider

import (
	"fmt"

	"dealradar/internal/domain"
)

type costB struct {
	Amount       *int64 `json:"amount"`
	CurrencyCode string `json:"currencyCode"`
}

type shippingB struct {
	Days *int `json:"days"`
}

type itemB struct {
	SKU      string     `json:"sku"`
	Seller   string     `json:"seller"`
	Name     string     `json:"name"`
	Cost     *costB     `json:"cost"`
	Shipping *shippingB `json:"shipping"`
	InStock  *bool      `json:"inStock"`
	URL      string     `json:"url"`
}

type responseB struct {
	Items *[]itemB `json:"items"`
}

// DecodeB преобразует ответ Provider B в доменные предложения
func DecodeB(body []byte, productID, providerID string) ([]domain.Offer, error) {
	var response *responseB
	if err := decodeJSON(body, &response); err != nil {
		return nil, fmt.Errorf("decode Provider B response: %w", err)
	}
	if response == nil || response.Items == nil {
		return nil, fmt.Errorf("provider B response misses items")
	}

	offers := make([]domain.Offer, 0, len(*response.Items))
	for i, item := range *response.Items {
		if item.Cost == nil || item.Cost.Amount == nil || item.Shipping == nil || item.Shipping.Days == nil || item.InStock == nil {
			return nil, fmt.Errorf("provider B items[%d] misses cost, shipping or inStock", i)
		}
		if item.SKU != productID || item.Seller != providerID {
			return nil, fmt.Errorf("provider B items[%d] has unexpected sku or seller", i)
		}
		offer := domain.Offer{
			ProductID:    item.SKU,
			ProviderID:   item.Seller,
			Title:        item.Name,
			Price:        domain.Money{AmountMinor: *item.Cost.Amount, Currency: item.Cost.CurrencyCode},
			URL:          item.URL,
			Available:    *item.InStock,
			DeliveryDays: *item.Shipping.Days,
		}
		if err := offer.Validate(); err != nil {
			return nil, fmt.Errorf("invalid Provider B items[%d]: %w", i, err)
		}
		offers = append(offers, offer)
	}
	return offers, nil
}
