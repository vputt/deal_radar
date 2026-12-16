package provider

import (
	"strings"
	"testing"
)

const (
	validBItem = `{"sku":"item-1","seller":"provider-b","name":"Item","cost":{"amount":699000,"currencyCode":"RUB"},"shipping":{"days":3},"inStock":true,"url":"https://example.test/item"}`
	validB     = `{"items":[` + validBItem + `]}`
)

func TestDecodeB(t *testing.T) {
	offers, err := DecodeB([]byte(validB), "item-1", "provider-b")
	if err != nil || len(offers) != 1 {
		t.Fatalf("offers=%+v err=%v", offers, err)
	}
	got := offers[0]
	if got.ProductID != "item-1" || got.ProviderID != "provider-b" || got.Title != "Item" ||
		got.Price.AmountMinor != 699000 || got.Price.Currency != "RUB" || !got.Available ||
		got.DeliveryDays != 3 || got.URL != "https://example.test/item" {
		t.Fatalf("unexpected offer: %+v", got)
	}

	for _, body := range []string{`{"items":[]}`, `{"items":[ ]}`} {
		emptyOffers, emptyErr := DecodeB([]byte(body), "item-1", "provider-b")
		if emptyErr != nil || len(emptyOffers) != 0 {
			t.Fatalf("empty response: offers=%+v err=%v", emptyOffers, emptyErr)
		}
	}

	zero := strings.Replace(validB, `"amount":699000`, `"amount":0`, 1)
	zero = strings.Replace(zero, `"days":3`, `"days":0`, 1)
	zero = strings.Replace(zero, `"inStock":true`, `"inStock":false`, 1)
	zero = strings.Replace(zero, `"currencyCode":"RUB"`, `"currencyCode":"USD"`, 1)
	offers, err = DecodeB([]byte(zero), "item-1", "provider-b")
	if err != nil || len(offers) != 1 || offers[0].Price.AmountMinor != 0 ||
		offers[0].Price.Currency != "USD" || offers[0].Available || offers[0].DeliveryDays != 0 {
		t.Fatalf("zero values: offers=%+v err=%v", offers, err)
	}

	offers, err = DecodeB([]byte(`{"items":[`+validBItem+`,`+validBItem+`]}`), "item-1", "provider-b")
	if err != nil || len(offers) != 2 {
		t.Fatalf("multiple items: offers=%+v err=%v", offers, err)
	}
}

func TestDecodeBRejectsInvalidResponses(t *testing.T) {
	invalidItem := strings.Replace(validBItem, `"amount":699000`, `"amount":-1`, 1)
	for _, tc := range []struct {
		name string
		body string
	}{
		{"missing items", `{}`},
		{"null items", `{"items":null}`},
		{"null response", `null`},
		{"missing cost", strings.Replace(validB, `"cost":{"amount":699000,"currencyCode":"RUB"},`, "", 1)},
		{"null cost", strings.Replace(validB, `"cost":{"amount":699000,"currencyCode":"RUB"}`, `"cost":null`, 1)},
		{"missing amount", strings.Replace(validB, `"amount":699000,`, "", 1)},
		{"null amount", strings.Replace(validB, `"amount":699000`, `"amount":null`, 1)},
		{"fraction amount", strings.Replace(validB, `"amount":699000`, `"amount":1.5`, 1)},
		{"bool amount", strings.Replace(validB, `"amount":699000`, `"amount":true`, 1)},
		{"overflow amount", strings.Replace(validB, `"amount":699000`, `"amount":9223372036854775808`, 1)},
		{"negative amount", strings.Replace(validB, `"amount":699000`, `"amount":-1`, 1)},
		{"missing currency", strings.Replace(validB, `"currencyCode":"RUB"`, `"currencyCode":""`, 1)},
		{"null shipping", strings.Replace(validB, `"shipping":{"days":3}`, `"shipping":null`, 1)},
		{"missing days", strings.Replace(validB, `"shipping":{"days":3}`, `"shipping":{}`, 1)},
		{"null days", strings.Replace(validB, `"days":3`, `"days":null`, 1)},
		{"negative days", strings.Replace(validB, `"days":3`, `"days":-1`, 1)},
		{"null stock", strings.Replace(validB, `"inStock":true`, `"inStock":null`, 1)},
		{"wrong stock type", strings.Replace(validB, `"inStock":true`, `"inStock":"true"`, 1)},
		{"other product", strings.Replace(validB, `"sku":"item-1"`, `"sku":"other"`, 1)},
		{"other provider", strings.Replace(validB, `"seller":"provider-b"`, `"seller":"other"`, 1)},
		{"missing title", strings.Replace(validB, `"name":"Item"`, `"name":""`, 1)},
		{"missing URL", strings.Replace(validB, `"url":"https://example.test/item"`, `"url":""`, 1)},
		{"invalid second item", `{"items":[` + validBItem + `,` + invalidItem + `]}`},
		{"malformed JSON", `{"items":[`},
		{"wrong top level", `[]`},
		{"second JSON value", validB + ` null`},
		{"trailing garbage", validB + ` ?`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			offers, err := DecodeB([]byte(tc.body), "item-1", "provider-b")
			if err == nil || offers != nil {
				t.Fatalf("expected error without offers, got %+v, %v", offers, err)
			}
		})
	}
}
