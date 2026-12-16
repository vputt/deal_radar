package provider

import (
	"strings"
	"testing"
)

const (
	validCOffer = `{"product_id":"item-1","provider_id":"provider-c","title":"Item","price_rub_minor":729000,"in_stock":true,"delivery_days":1,"deeplink":"https://example.test/offer"}`
	validC      = `{"offers":[` + validCOffer + `]}`
)

func TestDecodeC(t *testing.T) {
	offers, err := DecodeC([]byte(validC), "item-1", "provider-c")
	if err != nil || len(offers) != 1 {
		t.Fatalf("offers=%+v err=%v", offers, err)
	}
	got := offers[0]
	if got.ProductID != "item-1" || got.ProviderID != "provider-c" || got.Title != "Item" ||
		got.Price.AmountMinor != 729000 || got.Price.Currency != "RUB" || !got.Available ||
		got.DeliveryDays != 1 || got.URL != "https://example.test/offer" {
		t.Fatalf("unexpected offer: %+v", got)
	}

	offers, err = DecodeC([]byte(`{"offers":[]}`), "item-1", "provider-c")
	if err != nil || len(offers) != 0 {
		t.Fatalf("empty response: offers=%+v err=%v", offers, err)
	}

	zero := strings.Replace(validC, `"price_rub_minor":729000`, `"price_rub_minor":0`, 1)
	zero = strings.Replace(zero, `"in_stock":true`, `"in_stock":false`, 1)
	zero = strings.Replace(zero, `"delivery_days":1`, `"delivery_days":0`, 1)
	offers, err = DecodeC([]byte(zero), "item-1", "provider-c")
	if err != nil || len(offers) != 1 || offers[0].Price.AmountMinor != 0 ||
		offers[0].Available || offers[0].DeliveryDays != 0 {
		t.Fatalf("zero values: offers=%+v err=%v", offers, err)
	}

	offers, err = DecodeC([]byte(`{"offers":[`+validCOffer+`,`+validCOffer+`]}`), "item-1", "provider-c")
	if err != nil || len(offers) != 2 {
		t.Fatalf("multiple offers: offers=%+v err=%v", offers, err)
	}
}

func TestDecodeCRejectsInvalidResponses(t *testing.T) {
	invalidOffer := strings.Replace(validCOffer, `"price_rub_minor":729000`, `"price_rub_minor":-1`, 1)
	for _, tc := range []struct {
		name string
		body string
	}{
		{"missing offers", `{}`},
		{"null offers", `{"offers":null}`},
		{"null response", `null`},
		{"missing price", strings.Replace(validC, `"price_rub_minor":729000,`, "", 1)},
		{"null price", strings.Replace(validC, `"price_rub_minor":729000`, `"price_rub_minor":null`, 1)},
		{"fraction price", strings.Replace(validC, `"price_rub_minor":729000`, `"price_rub_minor":1.5`, 1)},
		{"bool price", strings.Replace(validC, `"price_rub_minor":729000`, `"price_rub_minor":true`, 1)},
		{"overflow price", strings.Replace(validC, `"price_rub_minor":729000`, `"price_rub_minor":9223372036854775808`, 1)},
		{"negative price", strings.Replace(validC, `"price_rub_minor":729000`, `"price_rub_minor":-1`, 1)},
		{"missing stock", strings.Replace(validC, `"in_stock":true,`, "", 1)},
		{"null stock", strings.Replace(validC, `"in_stock":true`, `"in_stock":null`, 1)},
		{"wrong stock type", strings.Replace(validC, `"in_stock":true`, `"in_stock":"true"`, 1)},
		{"missing delivery", strings.Replace(validC, `"delivery_days":1,`, "", 1)},
		{"null delivery", strings.Replace(validC, `"delivery_days":1`, `"delivery_days":null`, 1)},
		{"negative delivery", strings.Replace(validC, `"delivery_days":1`, `"delivery_days":-1`, 1)},
		{"other product", strings.Replace(validC, `"product_id":"item-1"`, `"product_id":"other"`, 1)},
		{"other provider", strings.Replace(validC, `"provider_id":"provider-c"`, `"provider_id":"other"`, 1)},
		{"missing title", strings.Replace(validC, `"title":"Item"`, `"title":""`, 1)},
		{"missing URL", strings.Replace(validC, `"deeplink":"https://example.test/offer"`, `"deeplink":""`, 1)},
		{"invalid second offer", `{"offers":[` + validCOffer + `,` + invalidOffer + `]}`},
		{"malformed JSON", `{"offers":[`},
		{"wrong top level", `[]`},
		{"second JSON value", validC + ` null`},
		{"trailing garbage", validC + ` ?`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			offers, err := DecodeC([]byte(tc.body), "item-1", "provider-c")
			if err == nil || offers != nil {
				t.Fatalf("expected error without offers, got %+v, %v", offers, err)
			}
		})
	}
}
