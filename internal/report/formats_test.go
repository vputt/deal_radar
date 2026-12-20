package report

import (
	"bytes"
	"dealradar/internal/app"
	"dealradar/internal/domain"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestHTMLEscapesProviderData(t *testing.T) {
	r := sampleResult()
	r.Products[0].Offers[0].Title = "<script>alert(1)</script>"
	var out bytes.Buffer
	if err := WriteHTML(&out, r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "&lt;script&gt;") || strings.Contains(out.String(), "<script>") {
		t.Fatal("unescaped offer title")
	}
}

func TestJSONMultipleProducts(t *testing.T) {
	r := sampleResult()
	r.Status = app.StatusPartial
	r.Products = append(r.Products, app.ProductResult{
		Product: domain.Product{ID: "second"}, Status: app.StatusFailed,
		Providers: []app.ProviderResult{{ProviderID: "b", Attempts: 2, Err: &app.SourceError{Category: "http_status", HTTPStatus: 500, Cause: errors.New("private body")}}},
	})
	var b bytes.Buffer
	if err := WriteJSON(&b, r); err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"generatedAt", "products", "offers", "bestOffer", "alerts", "providerErrors", "status", "productStatuses", "providerResults"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("missing %s", key)
		}
	}
	var best map[string]json.RawMessage
	if err := json.Unmarshal(fields["bestOffer"], &best); err != nil {
		t.Fatal(err)
	}
	if string(best["second"]) != "null" || !bytes.Contains(best["headphones-x"], []byte(`"amountMinor":749000`)) ||
		string(fields["alerts"]) != "[]" || !bytes.Contains(fields["providerErrors"], []byte(`"httpStatus":500`)) || strings.Contains(b.String(), "private body") {
		t.Fatalf("report: %s", &b)
	}
}

func TestMarkdownEscapesProductAndShowsAlert(t *testing.T) {
	r := sampleResult()
	r.Products[0].Product.Title = "x|y\n# example"
	r.Products[0].Alerts = []app.Alert{{Type: "price_drop", ProviderID: "provider-a", Currency: "RUB", AmountMinor: 749000}}
	var b bytes.Buffer
	if err := WriteMarkdown(&b, r); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Товар:", `x\|y`, "- Алерт: price\\_drop", "Лучшее предложение:"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("missing %q in %s", want, &b)
		}
	}
}
