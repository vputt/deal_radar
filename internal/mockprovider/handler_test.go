package mockprovider

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func request(t *testing.T, client *http.Client, method, address string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(req) //nolint:bodyclose // вызывающий тест закрывает тело ответа
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func TestNewHandlerSuccess(t *testing.T) {
	server := httptest.NewServer(NewHandler())
	defer server.Close()
	response := request(t, server.Client(), http.MethodGet, server.URL+"/provider-a/headphones-x")
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("unexpected response: status=%d type=%q", response.StatusCode, response.Header.Get("Content-Type"))
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 8 {
		t.Fatalf("unexpected fields: %v", fields)
	}
	var offer struct {
		ProductID    string `json:"productId"`
		ProviderID   string `json:"providerId"`
		Title        string `json:"title"`
		Price        *int64 `json:"price"`
		Currency     string `json:"currency"`
		Available    *bool  `json:"available"`
		DeliveryDays *int   `json:"deliveryDays"`
		Link         string `json:"link"`
	}
	if err := json.Unmarshal(body, &offer); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"productId", "providerId", "title", "price", "currency", "available", "deliveryDays", "link"} {
		if _, ok := fields[key]; !ok {
			t.Errorf("missing field %q", key)
		}
	}
	if offer.ProductID != "headphones-x" || offer.ProviderID != "provider-a" ||
		offer.Title != "Wireless Headphones X" || offer.Price == nil || *offer.Price != 749000 ||
		offer.Currency != "RUB" || offer.Available == nil || !*offer.Available ||
		offer.DeliveryDays == nil || *offer.DeliveryDays != 2 ||
		offer.Link != "https://provider-a.example/products/headphones-x" {
		t.Fatalf("unexpected offer: %+v", offer)
	}
}

func TestNewHandlerNotFound(t *testing.T) {
	server := httptest.NewServer(NewHandler())
	defer server.Close()
	for _, path := range []string{"/provider-a/unknown", "/provider-b/headphones-x", "/provider-a/a%2Fb"} {
		response := request(t, server.Client(), http.MethodGet, server.URL+path)
		if response.StatusCode != http.StatusNotFound {
			t.Errorf("%s: expected 404, got %d", path, response.StatusCode)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNewHandlerMethodNotAllowed(t *testing.T) {
	server := httptest.NewServer(NewHandler())
	defer server.Close()
	for _, method := range []string{http.MethodPost, http.MethodHead} {
		response := request(t, server.Client(), method, server.URL+"/provider-a/headphones-x")
		if response.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s: expected 405, got %d", method, response.StatusCode)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
