package mockprovider

type offerC struct {
	ProductID     string `json:"product_id"`
	ProviderID    string `json:"provider_id"`
	Title         string `json:"title"`
	PriceRUBMinor int64  `json:"price_rub_minor"`
	InStock       bool   `json:"in_stock"`
	DeliveryDays  int    `json:"delivery_days"`
	Deeplink      string `json:"deeplink"`
}

type responseC struct {
	Offers []offerC `json:"offers"`
}

func providerCOffers() map[string]responseC {
	return map[string]responseC{
		"headphones-x": {Offers: []offerC{{
			ProductID:     "headphones-x",
			ProviderID:    "provider-c",
			Title:         "Headphones X Special",
			PriceRUBMinor: 729000,
			InStock:       true,
			DeliveryDays:  1,
			Deeplink:      "https://provider-c.example/offers/headphones-x",
		}}},
		"keyboard-y": {Offers: []offerC{{
			ProductID:     "keyboard-y",
			ProviderID:    "provider-c",
			Title:         "Keyboard Y",
			PriceRUBMinor: 410000,
			InStock:       true,
			DeliveryDays:  1,
			Deeplink:      "https://provider-c.example/offers/keyboard-y",
		}}},
	}
}
