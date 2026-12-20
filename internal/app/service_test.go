package app

import (
	"context"
	"dealradar/internal/domain"
	"errors"
	"sync/atomic"
	"testing"
	"time"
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

func newTestService(t *testing.T, sources ...Source) *Service {
	t.Helper()
	service, err := NewService(sources, func() time.Time {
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
	if _, err := NewService([]Source{&fakeSource{id: "provider-a"}}, nil); err == nil {
		t.Fatal("nil time function accepted")
	}
	if _, err := NewService([]Source{&fakeSource{id: "provider-a"}, nil}, func() time.Time { return time.Time{} }); err == nil {
		t.Fatal("nil source in list accepted")
	}
}

func TestResultBudgetCancelsActiveRequest(t *testing.T) {
	started := make(chan struct{})
	slow := &fakeSource{id: "slow", fetch: func(ctx context.Context, _ domain.Product) (FetchResult, error) {
		close(started)
		<-ctx.Done()
		return FetchResult{}, ctx.Err()
	}}
	fast := &fakeSource{id: "provider-a", fetch: func(context.Context, domain.Product) (FetchResult, error) {
		<-started
		return FetchResult{Offers: []domain.Offer{sampleOffer()}}, nil
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	remaining := recordBytes
	_, err := newTestService(t, slow, fast).checkProduct(ctx, sampleProduct(), &remaining)
	if err == nil || remaining >= 0 || ctx.Err() != nil {
		t.Fatalf("remaining=%d err=%v context=%v", remaining, err, ctx.Err())
	}
}

func TestServiceCheckConcurrentSourcesAndOrder(t *testing.T) {
	started := make(chan string, 3)
	finished := make(chan string, 3)
	release := [3]chan struct{}{make(chan struct{}), make(chan struct{}), make(chan struct{})}
	sources := make([]Source, 3)
	for index, id := range []string{"provider-a", "provider-b", "provider-c"} {
		sources[index] = &fakeSource{id: id, fetch: func(ctx context.Context, _ domain.Product) (FetchResult, error) {
			started <- id
			select {
			case <-release[index]:
			case <-ctx.Done():
				return FetchResult{}, ctx.Err()
			}
			offer := sampleOffer()
			offer.ProviderID = id
			offer.Price.AmountMinor += int64(index) * 100
			finished <- id
			return FetchResult{Offers: []domain.Offer{offer}, Attempts: 1}, nil
		}}
	}
	service := newTestService(t, sources...)
	completed := make(chan RunResult, 1)
	go func() {
		result, checkErr := service.Check(t.Context(), []domain.Product{sampleProduct()})
		if checkErr != nil {
			t.Errorf("check: %v", checkErr)
		}
		completed <- result
	}()
	for range 3 {
		select {
		case <-started:
		case <-time.After(time.Second):
			for _, gate := range release {
				close(gate)
			}
			t.Fatal("sources did not start concurrently")
		}
	}
	for _, index := range []int{2, 1, 0} {
		close(release[index])
		select {
		case id := <-finished:
			if id != sources[index].ID() {
				t.Fatalf("unexpected completion order: %s", id)
			}
		case <-time.After(time.Second):
			t.Fatal("source did not finish")
		}
	}
	result := <-completed
	if result.Status != StatusOK || len(result.Products) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	product := result.Products[0]
	if len(product.Providers) != 3 || len(product.Offers) != 3 || product.BestOffer == nil || product.BestOffer.ProviderID != "provider-a" {
		t.Fatalf("unexpected product result: %+v", product)
	}
	for index, id := range []string{"provider-a", "provider-b", "provider-c"} {
		if product.Providers[index].ProviderID != id || product.Offers[index].ProviderID != id {
			t.Fatalf("results out of order: %+v", product)
		}
	}
}

func TestServiceCheckPartialAndFailed(t *testing.T) {
	failure := errors.New("provider unavailable")
	for _, tc := range []struct {
		name       string
		first      FetchResult
		firstErr   error
		wantStatus Status
		wantOffers int
	}{
		{name: "partial with empty success", wantStatus: StatusPartial},
		{name: "partial with offer", first: FetchResult{Offers: []domain.Offer{sampleOffer()}}, wantStatus: StatusPartial, wantOffers: 1},
		{name: "failed", firstErr: failure, wantStatus: StatusFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sources := []Source{
				&fakeSource{id: "provider-a", fetch: func(context.Context, domain.Product) (FetchResult, error) {
					return tc.first, tc.firstErr
				}},
				&fakeSource{id: "provider-b", fetch: func(context.Context, domain.Product) (FetchResult, error) {
					return FetchResult{Offers: []domain.Offer{sampleOffer()}, Attempts: 2}, failure
				}},
			}
			service := newTestService(t, sources...)
			result, err := service.Check(t.Context(), []domain.Product{sampleProduct()})
			if err != nil || result.Status != tc.wantStatus || result.Products[0].Status != tc.wantStatus {
				t.Fatalf("unexpected result: %+v, %v", result, err)
			}
			product := result.Products[0]
			if len(product.Offers) != tc.wantOffers || (product.BestOffer != nil) != (tc.wantOffers > 0) ||
				product.Providers[1].Attempts != 2 || !errors.Is(product.Providers[1].Err, failure) {
				t.Fatalf("unexpected product: %+v", product)
			}
		})
	}
}

func TestServiceCheckLimitsWorkersAndWaitsForCancellation(t *testing.T) {
	var active, peak atomic.Int32
	started := make(chan struct{}, maxWorkers)
	sources := make([]Source, maxWorkers+4)
	for index := range sources {
		sources[index] = &fakeSource{id: "provider", fetch: func(ctx context.Context, product domain.Product) (FetchResult, error) {
			if product.ID == "keyboard" {
				t.Error("second product started after cancellation")
				return FetchResult{}, ctx.Err()
			}
			current := active.Add(1)
			for {
				previous := peak.Load()
				if current <= previous || peak.CompareAndSwap(previous, current) {
					break
				}
			}
			started <- struct{}{}
			<-ctx.Done()
			active.Add(-1)
			return FetchResult{}, ctx.Err()
		}}
	}
	service := newTestService(t, sources...)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		second := sampleProduct()
		second.ID = "keyboard"
		_, checkErr := service.Check(ctx, []domain.Product{sampleProduct(), second})
		finished <- checkErr
	}()
	for range maxWorkers {
		select {
		case <-started:
		case <-time.After(time.Second):
			cancel()
			t.Fatal("workers did not start")
		}
	}
	cancel()
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) || active.Load() != 0 || peak.Load() != maxWorkers {
			t.Fatalf("cancellation: err=%v active=%d peak=%d", err, active.Load(), peak.Load())
		}
	case <-time.After(time.Second):
		t.Fatal("service did not stop after cancellation")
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
	service, err := NewService([]Source{source}, func() time.Time {
		nowCalls++
		return checkedAt
	})
	if err != nil {
		t.Fatal(err)
	}
	type requestKey struct{}
	ctx := context.WithValue(t.Context(), requestKey{}, "check-success")
	source.fetch = func(gotCtx context.Context, gotProduct domain.Product) (FetchResult, error) {
		if gotCtx.Value(requestKey{}) != "check-success" || gotCtx.Err() != nil || gotProduct != product {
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
	source := &fakeSource{id: "provider-a", fetch: func(context.Context, domain.Product) (FetchResult, error) {
		return FetchResult{Attempts: 1}, nil
	}}
	result, err := newTestService(t, source).Check(t.Context(), []domain.Product{sampleProduct()})
	if err != nil || result.Status != StatusOK || len(result.Products) != 1 {
		t.Fatalf("unexpected run result: %+v, %v", result, err)
	}
	got := result.Products[0]
	if got.Status != StatusOK || got.BestOffer != nil || len(got.Offers) != 0 || got.Providers[0].Err != nil {
		t.Fatalf("unexpected product result: %+v", got)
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

func TestServiceCheckMultipleProducts(t *testing.T) {
	first := sampleProduct()
	second := first
	second.ID = "keyboard"
	source := &fakeSource{id: "provider-a", fetch: func(_ context.Context, product domain.Product) (FetchResult, error) {
		if product.ID == first.ID {
			return FetchResult{}, errors.New("unavailable")
		}
		return FetchResult{Attempts: 1}, nil
	}}
	run, err := newTestService(t, source).Check(t.Context(), []domain.Product{first, second})
	if err != nil || run.Status != StatusPartial || len(run.Products) != 2 {
		t.Fatalf("run=%+v err=%v", run, err)
	}
	if run.Products[0].Product != first || run.Products[0].Status != StatusFailed ||
		run.Products[1].Product != second || run.Products[1].Status != StatusOK {
		t.Fatalf("unexpected products: %+v", run.Products)
	}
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
		{name: "invalid last product", ctx: t.Context(), products: []domain.Product{product, {ID: "bad"}}},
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
