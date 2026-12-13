package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"dealradar/internal/domain"
)

type fakeSource struct {
	id    string
	fetch func(context.Context, domain.Product) (FetchResult, error)
	calls int
}

func (s *fakeSource) ID() string { return s.id }

func (s *fakeSource) Fetch(ctx context.Context, product domain.Product) (FetchResult, error) {
	s.calls++
	return s.fetch(ctx, product)
}

func sampleProduct() domain.Product {
	return domain.Product{ID: "headphones-x", Title: "Headphones", Currency: "RUB"}
}

func sampleOffer() domain.Offer {
	return domain.Offer{
		ProductID:    "headphones-x",
		ProviderID:   "provider-a",
		Title:        "Headphones",
		Price:        domain.Money{AmountMinor: 749000, Currency: "RUB"},
		Available:    true,
		DeliveryDays: 2,
		URL:          "https://example.test/headphones-x",
	}
}

func newTestService(t *testing.T, source Source) *Service {
	t.Helper()
	service, err := NewService(source, func() time.Time {
		return time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestNewServiceRejectsInvalidDependencies(t *testing.T) {
	if _, err := NewService(nil, func() time.Time { return time.Time{} }); err == nil {
		t.Fatal("nil source accepted")
	}
	if _, err := NewService(&fakeSource{id: "provider-a"}, nil); err == nil {
		t.Fatal("nil time function accepted")
	}
}

func TestServiceCheckSuccess(t *testing.T) {
	product := sampleProduct()
	first := sampleOffer()
	second := sampleOffer()
	second.Price.AmountMinor = 699000
	second.URL = "https://example.test/cheaper"
	zone := time.FixedZone("test-zone", 3*60*60)
	checkedAt := time.Date(2026, 12, 13, 12, 30, 0, 0, zone)
	nowCalls := 0
	source := &fakeSource{id: "provider-a"}
	service, err := NewService(source, func() time.Time {
		nowCalls++
		return checkedAt
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	source.fetch = func(gotCtx context.Context, gotProduct domain.Product) (FetchResult, error) {
		if gotCtx != ctx || gotProduct != product {
			t.Errorf("unexpected fetch input: ctx=%v product=%+v", gotCtx, gotProduct)
		}
		return FetchResult{Offers: []domain.Offer{first, second}, Attempts: 1}, nil
	}

	result, err := service.Check(ctx, []domain.Product{product})
	if err != nil {
		t.Fatal(err)
	}
	if source.calls != 1 || nowCalls != 1 || result.Status != StatusOK ||
		!result.GeneratedAt.Equal(checkedAt) || result.GeneratedAt.Location() != time.UTC || len(result.Products) != 1 {
		t.Fatalf("unexpected run result: %+v, calls=%d, nowCalls=%d", result, source.calls, nowCalls)
	}
	got := result.Products[0]
	if got.Product != product || got.Status != StatusOK || len(got.Offers) != 2 ||
		got.BestOffer == nil || got.BestOffer.Price.AmountMinor != 699000 || len(got.Providers) != 1 {
		t.Fatalf("unexpected product result: %+v", got)
	}
	provider := got.Providers[0]
	if provider.ProductID != product.ID || provider.ProviderID != "provider-a" || provider.Attempts != 1 || provider.Err != nil {
		t.Fatalf("unexpected provider result: %+v", provider)
	}
}

func TestServiceCheckWithoutBestOffer(t *testing.T) {
	unavailable := sampleOffer()
	unavailable.Available = false
	otherCurrency := sampleOffer()
	otherCurrency.Price.Currency = "USD"
	for _, tc := range []struct {
		name   string
		offers []domain.Offer
	}{
		{name: "empty"},
		{name: "unavailable", offers: []domain.Offer{unavailable}},
		{name: "other currency", offers: []domain.Offer{otherCurrency}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := &fakeSource{id: "provider-a", fetch: func(context.Context, domain.Product) (FetchResult, error) {
				return FetchResult{Offers: tc.offers, Attempts: 1}, nil
			}}
			result, err := newTestService(t, source).Check(t.Context(), []domain.Product{sampleProduct()})
			if err != nil || result.Status != StatusOK || len(result.Products) != 1 {
				t.Fatalf("unexpected run result: %+v, %v", result, err)
			}
			got := result.Products[0]
			if got.Status != StatusOK || got.BestOffer != nil || len(got.Offers) != len(tc.offers) || got.Providers[0].Err != nil {
				t.Fatalf("unexpected product result: %+v", got)
			}
		})
	}
}

func TestServiceCheckSourceError(t *testing.T) {
	cause := errors.New("network failure")
	sourceErr := &SourceError{Category: "connection", Cause: cause}
	source := &fakeSource{id: "provider-a", fetch: func(context.Context, domain.Product) (FetchResult, error) {
		return FetchResult{Offers: []domain.Offer{sampleOffer()}, Attempts: 1}, sourceErr
	}}
	result, err := newTestService(t, source).Check(t.Context(), []domain.Product{sampleProduct()})
	if err != nil || result.Status != StatusFailed || len(result.Products) != 1 {
		t.Fatalf("unexpected run result: %+v, %v", result, err)
	}
	got := result.Products[0]
	if got.Status != StatusFailed || got.Offers != nil || got.BestOffer != nil || len(got.Providers) != 1 {
		t.Fatalf("unexpected product result: %+v", got)
	}
	provider := got.Providers[0]
	if provider.Attempts != 1 || provider.ProductID != "headphones-x" || provider.ProviderID != "provider-a" ||
		!errors.Is(provider.Err, cause) {
		t.Fatalf("unexpected provider result: %+v", provider)
	}
}

func TestServiceCheckCancellation(t *testing.T) {
	t.Run("before fetch", func(t *testing.T) {
		source := &fakeSource{id: "provider-a", fetch: func(context.Context, domain.Product) (FetchResult, error) {
			t.Fatal("fetch called for canceled context")
			return FetchResult{}, nil
		}}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		result, err := newTestService(t, source).Check(ctx, []domain.Product{sampleProduct()})
		if !errors.Is(err, context.Canceled) || source.calls != 0 || len(result.Products) != 0 {
			t.Fatalf("unexpected cancellation: %+v, %v", result, err)
		}
	})
	t.Run("during fetch", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		source := &fakeSource{id: "provider-a", fetch: func(ctx context.Context, _ domain.Product) (FetchResult, error) {
			cancel()
			return FetchResult{Attempts: 1}, ctx.Err()
		}}
		result, err := newTestService(t, source).Check(ctx, []domain.Product{sampleProduct()})
		if !errors.Is(err, context.Canceled) || source.calls != 1 || len(result.Products) != 0 {
			t.Fatalf("unexpected cancellation: %+v, %v", result, err)
		}
	})
}

func TestServiceCheckInvalidInput(t *testing.T) {
	product := sampleProduct()
	source := &fakeSource{id: "provider-a", fetch: func(context.Context, domain.Product) (FetchResult, error) {
		t.Fatal("fetch called for invalid input")
		return FetchResult{}, nil
	}}
	service := newTestService(t, source)
	for _, tc := range []struct {
		name     string
		ctx      context.Context
		products []domain.Product
	}{
		{name: "nil context", products: []domain.Product{product}},
		{name: "empty", ctx: t.Context()},
		{name: "multiple", ctx: t.Context(), products: []domain.Product{product, product}},
		{name: "invalid product", ctx: t.Context(), products: []domain.Product{{ID: "bad"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := service.Check(tc.ctx, tc.products)
			if err == nil || len(result.Products) != 0 || source.calls != 0 {
				t.Fatalf("unexpected result: %+v, %v, calls=%d", result, err, source.calls)
			}
		})
	}

	invalidSource := &fakeSource{id: "provider-a", fetch: func(context.Context, domain.Product) (FetchResult, error) {
		return FetchResult{Offers: []domain.Offer{{ProductID: product.ID}}, Attempts: 1}, nil
	}}
	result, err := newTestService(t, invalidSource).Check(t.Context(), []domain.Product{product})
	if err == nil || len(result.Products) != 0 || invalidSource.calls != 1 {
		t.Fatalf("invalid offer accepted: %+v, %v", result, err)
	}
}

func TestServiceCheckRepeatedCalls(t *testing.T) {
	source := &fakeSource{id: "provider-a"}
	source.fetch = func(context.Context, domain.Product) (FetchResult, error) {
		if source.calls == 1 {
			return FetchResult{Offers: []domain.Offer{sampleOffer()}, Attempts: 1}, nil
		}
		return FetchResult{Attempts: 1}, nil
	}
	service := newTestService(t, source)
	first, err := service.Check(t.Context(), []domain.Product{sampleProduct()})
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.Check(t.Context(), []domain.Product{sampleProduct()})
	if err != nil {
		t.Fatal(err)
	}
	if source.calls != 2 || len(first.Products[0].Offers) != 1 || first.Products[0].BestOffer == nil ||
		len(second.Products[0].Offers) != 0 || second.Products[0].BestOffer != nil {
		t.Fatalf("results share state: first=%+v second=%+v", first, second)
	}
}
