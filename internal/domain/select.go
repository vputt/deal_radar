package domain

import "fmt"

// SelectBest возвращает лучшее предложение из списка, или nil если подходящих нет
func SelectBest(product Product, offers []Offer) (*Offer, error) {
	if err := product.Validate(); err != nil {
		return nil, fmt.Errorf("invalid product: %w", err)
	}

	var best Offer
	found := false

	for _, offer := range offers {
		if err := offer.Validate(); err != nil {
			return nil, fmt.Errorf("invalid offer: %w", err)
		}
		if offer.ProductID != product.ID {
			return nil, fmt.Errorf("unexpected ProductID: %q, expected %q", offer.ProductID, product.ID)
		}
		if !offer.Available || offer.Price.Currency != product.Currency {
			continue
		}
		if !found || isBetter(offer, best) {
			best = offer
			found = true
		}
	}

	if !found {
		return nil, nil
	}
	return &best, nil
}

func isBetter(candidate, current Offer) bool {
	if candidate.Price.AmountMinor != current.Price.AmountMinor {
		return candidate.Price.AmountMinor < current.Price.AmountMinor
	}

	if candidate.DeliveryDays != current.DeliveryDays {
		return candidate.DeliveryDays < current.DeliveryDays
	}

	if candidate.ProviderID != current.ProviderID {
		return candidate.ProviderID < current.ProviderID
	}

	if candidate.URL != current.URL {
		return candidate.URL < current.URL
	}

	return candidate.Title < current.Title
}
