package report

import (
	"bytes"
	"dealradar/internal/app"
	"dealradar/internal/domain"
	"errors"
	"strings"
	"testing"
	"time"
)

func sampleResult() app.RunResult {
	product := domain.Product{ID: "headphones-x", Title: "Headphones", Currency: "RUB"}
	offer := domain.Offer{ProductID: product.ID, ProviderID: "provider-a", Title: "Headphones", Price: domain.Money{AmountMinor: 749000, Currency: "RUB"}, Available: true, DeliveryDays: 2, URL: "https://example.test/offer"}
	return app.RunResult{GeneratedAt: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC), Status: app.StatusOK, Products: []app.ProductResult{{Product: product, Offers: []domain.Offer{offer}, BestOffer: &offer, Providers: []app.ProviderResult{{ProductID: product.ID, ProviderID: "provider-a", Attempts: 1}}, Status: app.StatusOK}}}
}

func TestWriteTextSuccess(t *testing.T) {
	var output bytes.Buffer
	if err := WriteText(&output, sampleResult()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2026-12-13T09:00:00Z", "headphones-x", "provider-a", "749000 минимальных единиц RUB", "Лучшее предложение", "https://example.test/offer", "попыток: 1", "Headphones"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("missing %q in %q", want, output.String())
		}
	}
}

func TestWriteTextWithoutBestOffer(t *testing.T) {
	result := sampleResult()
	result.Products[0].Offers = nil
	result.Products[0].BestOffer = nil
	var output bytes.Buffer
	if err := WriteText(&output, result); err != nil || !strings.Contains(output.String(), "Лучшее предложение: отсутствует") {
		t.Fatalf("output=%q err=%v", output.String(), err)
	}
}

func TestWriteTextProviderError(t *testing.T) {
	result := sampleResult()
	result.Status = app.StatusFailed
	result.Products[0].Status = app.StatusFailed
	result.Products[0].Offers = nil
	result.Products[0].BestOffer = nil
	result.Products[0].Providers[0].Err = &app.SourceError{Category: "http_status", HTTPStatus: 500, Cause: errors.New("secret response")}
	var output bytes.Buffer
	if err := WriteText(&output, result); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "сервер провайдера вернул ошибку (HTTP 500)") || strings.Contains(output.String(), "secret response") {
		t.Fatalf("unexpected output: %q", output.String())
	}
}

func TestWriteTextPartial(t *testing.T) {
	result := sampleResult()
	result.Status = app.StatusPartial
	result.Products[0].Status = app.StatusPartial
	result.Products[0].Providers = append(result.Products[0].Providers, app.ProviderResult{
		ProductID: "headphones-x", ProviderID: "provider-b", Attempts: 2,
		Err: &app.SourceError{Category: "http_status", HTTPStatus: 500, Cause: errors.New("secret response")},
	})
	var output bytes.Buffer
	if err := WriteText(&output, result); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	first, second := strings.Index(text, `Провайдер: "provider-a"`), strings.Index(text, `Провайдер: "provider-b"`)
	if !strings.Contains(text, "Статус: PARTIAL") || first < 0 || second <= first ||
		!strings.Contains(text, "попыток: 2, ERROR") || strings.Contains(text, "secret response") {
		t.Fatalf("unexpected partial report: %q", text)
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWriteTextWriterError(t *testing.T) {
	want := errors.New("write failed")
	if err := WriteText(failingWriter{err: want}, sampleResult()); !errors.Is(err, want) {
		t.Fatalf("expected writer error, got %v", err)
	}
}
