package cli

import (
	"context"
	"dealradar/internal/app"
	"dealradar/internal/config"
	"dealradar/internal/domain"
	"dealradar/internal/provider"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type testSource struct {
	started chan struct{}
	calls   int
}

func (*testSource) ID() string { return "shop" }

func (s *testSource) Fetch(ctx context.Context, _ domain.Product) (app.FetchResult, error) {
	s.calls++
	switch s.calls {
	case 1:
		close(s.started)
		<-ctx.Done()
		return app.FetchResult{}, ctx.Err()
	case 2:
		return app.FetchResult{Attempts: 1}, errors.New("unavailable")
	}
	return app.FetchResult{Attempts: 1}, nil
}

func TestMonitorStopsOnCancel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	synctest.Test(t, func(t *testing.T) {
		src := &testSource{calls: 1}
		r := runner{
			opts:    options{historyPath: path, monitor: time.Minute},
			sources: []app.Source{src},
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		time.AfterFunc(90*time.Second, cancel)
		products := []domain.Product{{ID: "x", Title: "Item", Currency: "RUB"}}
		if code := r.runChecks(ctx, products, io.Discard, io.Discard); code != 0 || src.calls != 3 {
			t.Fatalf("code=%d calls=%d", code, src.calls)
		}
	})
}

func TestServerCheck(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		src := &testSource{started: make(chan struct{})}
		r := runner{
			opts:    options{historyPath: filepath.Join(dir, "history.jsonl")},
			cfg:     config.Config{Products: []domain.Product{{ID: "x", Title: "Item", Currency: "RUB"}}},
			sources: provider.WithCache([]app.Source{src}, time.Minute),
		}
		handler := r.handler(log.New(io.Discard, "", 0))
		check := func(ctx context.Context, query string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodPost, "/check?"+query, nil))
			return w
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go check(ctx, "all=true")
		<-src.started
		if got := check(t.Context(), "product=x").Code; got != http.StatusTooManyRequests {
			t.Fatalf("concurrent check: %d", got)
		}
		cancel()
		synctest.Wait()
		for _, want := range []string{`"status":"FAILED"`, `"attempts":1`, `"cachedAt"`} {
			w := check(t.Context(), "product=x")
			if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), want) {
				t.Fatalf("expected %s, got %d %s", want, w.Code, w.Body)
			}
		}
		time.Sleep(time.Minute)
		if w := check(t.Context(), "all=true"); w.Code != http.StatusOK || src.calls != 4 {
			t.Fatalf("after TTL: status=%d calls=%d", w.Code, src.calls)
		}
	})
}
