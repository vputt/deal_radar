package provider

import (
	"dealradar/internal/domain"
	"encoding/json"
	"fmt"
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
	Items json.RawMessage `json:"items"`
}

// DecodeB преобразует ответ Provider B в доменные предложения
func DecodeB(body []byte, productID, providerID string) ([]domain.Offer, error) {
	var response responseB
	if err := decodeJSON(body, &response); err != nil {
		return nil, fmt.Errorf("decode Provider B response: %w", err)
	}
	offers, err := decodeOffers(response.Items, productID, providerID, itemB.offer)
	if err != nil {
		return nil, fmt.Errorf("provider B items: %w", err)
	}
	return offers, nil
}

func (item itemB) offer(productID, providerID string) (domain.Offer, error) {
	if item.Cost == nil || item.Cost.Amount == nil || item.Shipping == nil || item.Shipping.Days == nil || item.InStock == nil {
		return domain.Offer{}, fmt.Errorf("misses cost, shipping or inStock")
	}
	if item.SKU != productID || item.Seller != providerID {
		return domain.Offer{}, fmt.Errorf("has unexpected sku or seller")
	}
	return domain.Offer{
		ProductID:    item.SKU,
		ProviderID:   item.Seller,
		Title:        item.Name,
		Price:        domain.Money{AmountMinor: *item.Cost.Amount, Currency: item.Cost.CurrencyCode},
		URL:          item.URL,
		Available:    *item.InStock,
		DeliveryDays: *item.Shipping.Days,
	}, nil
}
