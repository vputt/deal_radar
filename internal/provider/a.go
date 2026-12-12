// Package provider преобразует ответы поставщиков в доменные предложения
package provider

import (
	"bytes"
	"dealradar/internal/domain"
	"encoding/json"
	"fmt"
	"io"
)

type responseA struct {
	ProductID    string `json:"productId"`
	ProviderID   string `json:"providerId"`
	Title        string `json:"title"`
	Price        *int64 `json:"price"`
	Currency     string `json:"currency"`
	Available    *bool  `json:"available"`
	DeliveryDays *int   `json:"deliveryDays"`
	Link         string `json:"link"`
}

// DecodeA преобразует ответ Provider A в доменное предложение
func DecodeA(body []byte, productID, providerID string) ([]domain.Offer, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	var response *responseA
	if err := decoder.Decode(&response); err != nil {
		return nil, fmt.Errorf("decode Provider A response: %w", err)
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("provider A response contains multiple JSON values")
		}
		return nil, fmt.Errorf("decode trailing Provider A data: %w", err)
	}
	if response == nil {
		return nil, nil
	}
	if response.ProductID != productID {
		return nil, fmt.Errorf("unexpected productId: %q", response.ProductID)
	}
	if response.ProviderID != providerID {
		return nil, fmt.Errorf("unexpected providerId: %q", response.ProviderID)
	}
	if response.Price == nil || response.Available == nil || response.DeliveryDays == nil {
		return nil, fmt.Errorf("provider A response misses price, available or deliveryDays")
	}

	offer := domain.Offer{
		ProductID:  response.ProductID,
		ProviderID: response.ProviderID,
		Title:      response.Title,
		Price: domain.Money{
			AmountMinor: *response.Price,
			Currency:    response.Currency,
		},
		URL:          response.Link,
		Available:    *response.Available,
		DeliveryDays: *response.DeliveryDays,
	}
	if err := offer.Validate(); err != nil {
		return nil, fmt.Errorf("invalid Provider A offer: %w", err)
	}
	return []domain.Offer{offer}, nil
}
