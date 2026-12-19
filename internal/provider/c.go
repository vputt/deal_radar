package provider

import (
	"dealradar/internal/domain"
	"encoding/json"
	"fmt"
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
	Offers json.RawMessage `json:"offers"`
}

// DecodeC преобразует ответ Provider C в доменные предложения
func DecodeC(body []byte, productID, providerID string) ([]domain.Offer, error) {
	var response responseC
	if err := decodeJSON(body, &response); err != nil {
		return nil, fmt.Errorf("decode Provider C response: %w", err)
	}
	offers, err := decodeOffers(response.Offers, productID, providerID, offerC.offer)
	if err != nil {
		return nil, fmt.Errorf("provider C offers: %w", err)
	}
	return offers, nil
}

func (item offerC) offer(productID, providerID string) (domain.Offer, error) {
	if item.PriceRUBMinor == nil || item.InStock == nil || item.DeliveryDays == nil {
		return domain.Offer{}, fmt.Errorf("misses price, in_stock or delivery_days")
	}
	if item.ProductID != productID || item.ProviderID != providerID {
		return domain.Offer{}, fmt.Errorf("has unexpected product_id or provider_id")
	}
	return domain.Offer{
		ProductID:    item.ProductID,
		ProviderID:   item.ProviderID,
		Title:        item.Title,
		Price:        domain.Money{AmountMinor: *item.PriceRUBMinor, Currency: "RUB"},
		URL:          item.Deeplink,
		Available:    *item.InStock,
		DeliveryDays: *item.DeliveryDays,
	}, nil
}
