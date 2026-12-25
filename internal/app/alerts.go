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
	return MonitorAlerts(product, best, previousMinor, 0)
}

// MonitorAlerts при положительном пороге учитывает только новые пересечения цели и значимые снижения
func MonitorAlerts(product domain.Product, best *domain.Offer, previousMinor *int64, minDrop int64) []Alert {
	if best == nil {
		return nil
	}
	alert := Alert{ProductID: product.ID, ProviderID: best.ProviderID, AmountMinor: best.Price.AmountMinor, Currency: best.Price.Currency}
	var alerts []Alert
	if target := product.TargetPriceMinor; target != nil && alert.AmountMinor <= *target &&
		(minDrop == 0 || previousMinor == nil || *previousMinor > *target) {
		alert.Type = "target_price_reached"
		alerts = append(alerts, alert)
	}
	if previousMinor != nil && *previousMinor-alert.AmountMinor >= max(1, minDrop) {
		alert.Type = "price_drop"
		alerts = append(alerts, alert)
	}
	return alerts
}
