package provider

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

const validA = `{"productId":"item-1","providerId":"provider-a","title":"Item","price":749000,"currency":"RUB","available":true,"deliveryDays":2,"link":"https://example.test/item"}`

func TestDecodeA(t *testing.T) {
	offers, err := DecodeA([]byte(validA), "item-1", "provider-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(offers) != 1 || offers[0].Price.AmountMinor != 749000 || offers[0].Price.Currency != "RUB" ||
		!offers[0].Available || offers[0].DeliveryDays != 2 || offers[0].URL != "https://example.test/item" {
		t.Fatalf("unexpected offers: %+v", offers)
	}

	zero := strings.Replace(validA, `"price":749000`, `"price":0`, 1)
	zero = strings.Replace(zero, `"available":true`, `"available":false`, 1)
	zero = strings.Replace(zero, `"deliveryDays":2`, `"deliveryDays":0`, 1)
	zero = strings.Replace(zero, `"currency":"RUB"`, `"currency":"USD"`, 1)
	offers, err = DecodeA([]byte(zero), "item-1", "provider-a")
	if err != nil || len(offers) != 1 || offers[0].Price.AmountMinor != 0 || offers[0].Available ||
		offers[0].DeliveryDays != 0 || offers[0].Price.Currency != "USD" {
		t.Fatalf("unexpected zero values: %+v, %v", offers, err)
	}
}

func TestDecodeARejectsInvalidResponses(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"missing price", strings.Replace(validA, `"price":749000,`, "", 1)},
		{"null price", strings.Replace(validA, `"price":749000`, `"price":null`, 1)},
		{"missing available", strings.Replace(validA, `"available":true,`, "", 1)},
		{"null available", strings.Replace(validA, `"available":true`, `"available":null`, 1)},
		{"missing delivery", strings.Replace(validA, `,"deliveryDays":2`, "", 1)},
		{"null delivery", strings.Replace(validA, `"deliveryDays":2`, `"deliveryDays":null`, 1)},
		{"fraction price", strings.Replace(validA, `"price":749000`, `"price":1.5`, 1)},
		{"string price", strings.Replace(validA, `"price":749000`, `"price":"749000"`, 1)},
		{"bool price", strings.Replace(validA, `"price":749000`, `"price":true`, 1)},
		{"overflow price", strings.Replace(validA, `"price":749000`, `"price":9223372036854775808`, 1)},
		{"negative price", strings.Replace(validA, `"price":749000`, `"price":-1`, 1)},
		{"negative delivery", strings.Replace(validA, `"deliveryDays":2`, `"deliveryDays":-1`, 1)},
		{"missing title", strings.Replace(validA, `"title":"Item"`, `"title":""`, 1)},
		{"missing currency", strings.Replace(validA, `"currency":"RUB"`, `"currency":null`, 1)},
		{"missing link", strings.Replace(validA, `"link":"https://example.test/item"`, `"link":""`, 1)},
		{"other product", strings.Replace(validA, `"productId":"item-1"`, `"productId":"other"`, 1)},
		{"other provider", strings.Replace(validA, `"providerId":"provider-a"`, `"providerId":"other"`, 1)},
		{"empty", ""},
		{"malformed", "{"},
		{"empty object", "{}"},
		{"array", "[]"},
		{"second value", validA + ` null`},
		{"trailing garbage", validA + ` ?`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			offers, err := DecodeA([]byte(tc.body), "item-1", "provider-a")
			if err == nil || offers != nil {
				t.Fatalf("expected error without offers, got %+v, %v", offers, err)
			}
		})
	}
}

func TestDecodeASpecialValues(t *testing.T) {
	offers, err := DecodeA([]byte("null"), "item-1", "provider-a")
	if err != nil || len(offers) != 0 {
		t.Fatalf("null response: %+v, %v", offers, err)
	}

	maxPrice := strings.Replace(validA, `"price":749000`, `"price":9223372036854775807`, 1)
	maxPrice = strings.Replace(maxPrice, `"available":true`, `"available":false`, 1)
	maxPrice = strings.Replace(maxPrice, `"link":"https://example.test/item"`, `"link":"https://example.test/item","other":123`, 1)
	offers, err = DecodeA([]byte(maxPrice), "item-1", "provider-a")
	if err != nil || len(offers) != 1 || offers[0].Price.AmountMinor != math.MaxInt64 {
		t.Fatalf("maximum price and extra field: %+v, %v", offers, err)
	}
}

func TestDecodeARejectsWrongFieldType(t *testing.T) {
	wrong := strings.Replace(validA, `"available":true`, `"available":"true"`, 1)
	_, err := DecodeA([]byte(wrong), "item-1", "provider-a")
	var typeErr *json.UnmarshalTypeError
	if !errors.As(err, &typeErr) || typeErr.Field != "available" {
		t.Fatalf("expected available type error, got %v", err)
	}
}
