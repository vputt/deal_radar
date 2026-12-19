package app

import "dealradar/internal/domain"

// Alert хранит причину уведомления и цену выбранного предложения
type Alert struct {
	Type        string `json:"type"`
	ProductID   string `json:"productId"`
	ProviderID  string `json:"providerId"`
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
}

// PriceAlerts сравнивает лучшую цену с целью и предыдущей ценой в той же валюте
func PriceAlerts(product domain.Product, best *domain.Offer, previousMinor *int64) []Alert {
	if best == nil {
		return nil
	}
	alert := Alert{ProductID: product.ID, ProviderID: best.ProviderID, AmountMinor: best.Price.AmountMinor, Currency: best.Price.Currency}
	var alerts []Alert
	if product.TargetPriceMinor != nil && alert.AmountMinor <= *product.TargetPriceMinor {
		alert.Type = "target_price_reached"
		alerts = append(alerts, alert)
	}
	if previousMinor != nil && alert.AmountMinor < *previousMinor {
		alert.Type = "price_drop"
		alerts = append(alerts, alert)
	}
	return alerts
}
