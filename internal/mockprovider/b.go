package mockprovider

type itemB struct {
	SKU      string `json:"sku"`
	Seller   string `json:"seller"`
	Name     string `json:"name"`
	Cost     costB  `json:"cost"`
	Shipping shipB  `json:"shipping"`
	InStock  bool   `json:"inStock"`
	URL      string `json:"url"`
}

type costB struct {
	Amount       int64  `json:"amount"`
	CurrencyCode string `json:"currencyCode"`
}

type shipB struct {
	Days int `json:"days"`
}

type responseB struct {
	Items []itemB `json:"items"`
}

type responseD struct {
	Items   []itemB `json:"items"`
	HasMore bool    `json:"hasMore"`
}

func providerBOffers() map[string]responseB {
	return map[string]responseB{
		"headphones-x": {Items: []itemB{{
			SKU:      "headphones-x",
			Seller:   "provider-b",
			Name:     "Headphones X",
			Cost:     costB{Amount: 699000, CurrencyCode: "RUB"},
			Shipping: shipB{Days: 3},
			InStock:  true,
			URL:      "https://provider-b.example/items/headphones-x",
		}}},
		"keyboard-y": {Items: []itemB{{
			SKU:      "keyboard-y",
			Seller:   "provider-b",
			Name:     "Keyboard Y",
			Cost:     costB{Amount: 430000, CurrencyCode: "RUB"},
			Shipping: shipB{Days: 3},
			InStock:  true,
			URL:      "https://provider-b.example/items/keyboard-y",
		}}},
	}
}
