package config

import (
	"strings"
	"testing"
	"time"
)

const validConfigJSON = `{
  "timeoutMs": 1000,
  "retryCount": 0,
  "products": [
    {"id":"headphones-x","title":"Headphones","currency":"RUB","targetPriceMinor":700000}
  ],
  "providers": [
    {"id":"provider-a","url":"http://localhost:8000/a/{productId}"}
  ]
}`

func TestDecode(t *testing.T) {
	cfg, err := Decode(strings.NewReader(validConfigJSON))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Timeout != time.Second || cfg.RetryCount != 0 {
		t.Errorf("unexpected settings: timeout=%v, retryCount=%d", cfg.Timeout, cfg.RetryCount)
	}
	if len(cfg.Products) != 1 || len(cfg.Providers) != 1 {
		t.Fatalf("unexpected number of products or providers: %+v", cfg)
	}

	p := cfg.Products[0]
	if p.ID != "headphones-x" || p.Title != "Headphones" || p.Currency != "RUB" ||
		p.TargetPriceMinor == nil || *p.TargetPriceMinor != 700000 {
		t.Errorf("unexpected product: %+v", p)
	}

	provider := cfg.Providers[0]
	if provider.ID != "provider-a" || provider.Adapter != "a" {
		t.Errorf("unexpected provider: %+v", provider)
	}
	gotURL, err := provider.Endpoint.URL(p.ID)
	if err != nil || gotURL != "http://localhost:8000/a/headphones-x" {
		t.Errorf("Endpoint.URL() = %q, %v", gotURL, err)
	}
}

func TestDecodeTargetPrice(t *testing.T) {
	zero := int64(0)
	tests := []struct {
		name string
		json string
		want *int64
	}{
		{name: "absent", json: ""},
		{name: "zero", json: `,"targetPriceMinor":0`, want: &zero},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := strings.Replace(validConfigJSON, `,"targetPriceMinor":700000`, tt.json, 1)
			cfg, err := Decode(strings.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			got := cfg.Products[0].TargetPriceMinor
			if (got == nil) != (tt.want == nil) ||
				(got != nil && tt.want != nil && *got != *tt.want) {
				t.Errorf("unexpected target price: got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDecodeMultipleProductsAndProviders(t *testing.T) {
	raw := strings.Replace(validConfigJSON, `"retryCount": 0`, `"retryCount": 2`, 1)
	raw = strings.Replace(raw, `"targetPriceMinor":700000}`,
		`"targetPriceMinor":700000},{"id":"keyboard-y","title":"Keyboard","currency":"RUB"}`, 1)
	raw = strings.Replace(raw, `http://localhost:8000/a/{productId}"}`,
		`http://localhost:8000/a/{productId}"},
		{"id":"provider-b","url":"http://localhost:8000/b/{productId}"},
		{"id":"provider-c","url":"http://localhost:8000/c/{productId}"},
		{"id":"shop-one","adapter":"a","url":"http://localhost:8000/shop/{productId}"}`, 1)

	cfg, err := Decode(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RetryCount != 2 || len(cfg.Products) != 2 || len(cfg.Providers) != 4 {
		t.Fatalf("unexpected decoded config: %+v", cfg)
	}
	if got, err := cfg.Product("keyboard-y"); err != nil || got.ID != "keyboard-y" {
		t.Errorf("Product(keyboard-y) = %+v, %v", got, err)
	}
	if _, err := cfg.Product("missing"); err == nil {
		t.Error("Product(missing) should fail")
	}
	if cfg.Providers[3].Adapter != "a" || cfg.Providers[3].ID != "shop-one" {
		t.Errorf("explicit adapter was lost: %+v", cfg.Providers[3])
	}
}

func TestDecodeRejectsInvalidConfig(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
	}{
		{"missing timeout", `"timeoutMs": 1000,`, ""},
		{"zero timeout", `"timeoutMs": 1000`, `"timeoutMs": 0`},
		{"overflow timeout", `"timeoutMs": 1000`, `"timeoutMs": 9223372036855`},
		{"negative retry", `"retryCount": 0`, `"retryCount": -1`},
		{"retry overflow", `"retryCount": 0`, `"retryCount": 9223372036854775807`},
		{"null target", `"targetPriceMinor":700000`, `"targetPriceMinor":null`},
		{"fractional target", `"targetPriceMinor":700000`, `"targetPriceMinor":1.5`},
		{"negative target", `"targetPriceMinor":700000`, `"targetPriceMinor":-1`},
		{"blank provider ID", `"id":"provider-a"`, `"id":"   "`},
		{"unknown adapter", `"id":"provider-a"`, `"id":"shop-one"`},
		{"bad URL", `"http://localhost:8000/a/{productId}"`, `"ftp://localhost/a/{productId}"`},
		{"unknown field", `"retryCount": 0`, `"retryCount": 0, "unexpected": true`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := strings.Replace(validConfigJSON, tt.from, tt.to, 1)
			if raw == validConfigJSON {
				t.Fatalf("test replacement did not match %q", tt.from)
			}
			if _, err := Decode(strings.NewReader(raw)); err == nil {
				t.Fatal("Decode() accepted invalid config")
			}
		})
	}
}

func TestDecodeRejectsAdditionalJSON(t *testing.T) {
	if _, err := Decode(strings.NewReader(validConfigJSON + ` {}`)); err == nil {
		t.Fatal("Decode() accepted two JSON documents")
	}
}

func TestDecodeRejectsInvalidCollections(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
	}{
		{"empty products", `"products": [
    {"id":"headphones-x","title":"Headphones","currency":"RUB","targetPriceMinor":700000}
  ]`, `"products": []`},
		{"empty providers", `"providers": [
    {"id":"provider-a","url":"http://localhost:8000/a/{productId}"}
  ]`, `"providers": []`},
		{"duplicate product", `"targetPriceMinor":700000}`, `"targetPriceMinor":700000},{"id":"headphones-x","title":"Other","currency":"RUB"}`},
		{"duplicate provider", `"http://localhost:8000/a/{productId}"}`, `"http://localhost:8000/a/{productId}"},{"id":"provider-a","url":"http://localhost:8000/a/{productId}"}`},
		{"invalid other product", `"targetPriceMinor":700000}`, `"targetPriceMinor":700000},{"id":"other","title":"","currency":"RUB"}`},
		{"unknown product field", `"title":"Headphones"`, `"title":"Headphones","typo":true`},
		{"unknown provider field", `"id":"provider-a","url"`, `"id":"provider-a","typo":true,"url"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := strings.Replace(validConfigJSON, tt.from, tt.to, 1)
			if raw == validConfigJSON {
				t.Fatalf("test replacement did not match %q", tt.from)
			}
			if _, err := Decode(strings.NewReader(raw)); err == nil {
				t.Fatal("Decode() accepted invalid collection")
			}
		})
	}
}
