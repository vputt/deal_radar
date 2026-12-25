package app

import (
	"dealradar/internal/domain"
	"testing"
)

func TestMonitorAlerts(t *testing.T) {
	target := int64(100)
	product := domain.Product{TargetPriceMinor: &target}
	for _, tc := range []struct {
		before, now int64
		want        string
	}{
		{100, 100, ""},
		{99, 98, ""},
		{101, 100, "target_price_reached"},
		{99, 89, "price_drop"},
	} {
		alerts := MonitorAlerts(product, &domain.Offer{Price: domain.Money{AmountMinor: tc.now}}, &tc.before, 10)
		if tc.want == "" && len(alerts) != 0 || tc.want != "" && (len(alerts) != 1 || alerts[0].Type != tc.want) {
			t.Errorf("%d -> %d: %v", tc.before, tc.now, alerts)
		}
	}
}

func TestPriceAlerts(t *testing.T) {
	zero, one := int64(0), int64(1)
	best := &domain.Offer{ProviderID: "shop", Price: domain.Money{Currency: "RUB"}}
	for _, tc := range []struct {
		name             string
		offer            *domain.Offer
		target, previous *int64
		want             []string
	}{
		{"no winner", nil, &zero, &one, nil},
		{"first observation", best, nil, nil, nil},
		{"equal previous", best, nil, &zero, nil},
		{"equal target", best, &zero, nil, []string{"target_price_reached"}},
		{"both", best, &zero, &one, []string{"target_price_reached", "price_drop"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			alerts := PriceAlerts(domain.Product{ID: "item", TargetPriceMinor: tc.target}, tc.offer, tc.previous)
			if len(alerts) != len(tc.want) {
				t.Fatalf("alerts=%+v", alerts)
			}
			for i, kind := range tc.want {
				if alerts[i] != (Alert{Type: kind, ProductID: "item", ProviderID: "shop", Currency: "RUB"}) {
					t.Fatalf("alert=%+v", alerts[i])
				}
			}
		})
	}
}
