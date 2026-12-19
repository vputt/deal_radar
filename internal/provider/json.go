package provider

import (
	"bytes"
	"dealradar/internal/domain"
	"encoding/json"
	"fmt"
)

func decodeJSON(body []byte, target any) error {
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("decode JSON response: %w", err)
	}
	return nil
}

// decodeOffers разбирает массив по одному предложению после проверки синтаксиса JSON
func decodeOffers[T any](
	raw json.RawMessage, productID, providerID string,
	convert func(T, string, string) (domain.Offer, error),
) ([]domain.Offer, error) {
	if len(raw) == 0 || raw[0] != '[' {
		return nil, fmt.Errorf("expected an array of offers")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if _, err := decoder.Token(); err != nil {
		return nil, fmt.Errorf("read array: %w", err)
	}
	offers := []domain.Offer{}
	for decoder.More() {
		var item T
		if err := decoder.Decode(&item); err != nil {
			return nil, fmt.Errorf("decode item %d: %w", len(offers), err)
		}
		offer, err := convert(item, productID, providerID)
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", len(offers), err)
		}
		if err := offer.Validate(); err != nil {
			return nil, fmt.Errorf("invalid item %d: %w", len(offers), err)
		}
		offers = append(offers, offer)
	}
	return offers, nil
}
