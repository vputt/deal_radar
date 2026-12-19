package mockprovider

type responseA struct {
	ProductID    string `json:"productId"`
	ProviderID   string `json:"providerId"`
	Title        string `json:"title"`
	Price        int64  `json:"price"`
	Currency     string `json:"currency"`
	Available    bool   `json:"available"`
	DeliveryDays int    `json:"deliveryDays"`
	Link         string `json:"link"`
}

func providerAOffers() map[string]responseA {
	return map[string]responseA{
		"headphones-x": {
			ProductID:    "headphones-x",
			ProviderID:   "provider-a",
			Title:        "Wireless Headphones X",
			Price:        749000,
			Currency:     "RUB",
			Available:    true,
			DeliveryDays: 2,
			Link:         "https://provider-a.example/products/headphones-x",
		},
		"keyboard-y": {
			ProductID:    "keyboard-y",
			ProviderID:   "provider-a",
			Title:        "Keyboard Y",
			Price:        420000,
			Currency:     "RUB",
			Available:    true,
			DeliveryDays: 2,
			Link:         "https://provider-a.example/products/keyboard-y",
		},
	}
}
