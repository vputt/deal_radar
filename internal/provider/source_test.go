package provider

import (
	"context"
	"dealradar/internal/app"
	"dealradar/internal/domain"
	"dealradar/internal/httpclient"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var _ app.Source = (*HTTPSource)(nil)

func makeSource(t *testing.T, client *http.Client, timeout time.Duration, rawURL string) *HTTPSource {
	t.Helper()
	endpoint, err := httpclient.ParseEndpoint(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	httpClient, err := httpclient.New(client, timeout, 0)
	if err != nil {
		t.Fatal(err)
	}
	source, err := NewHTTPSource("provider-a", endpoint, DecodeA, httpClient)
	if err != nil {
		t.Fatal(err)
	}
	return source
}

func TestHTTPSourceFetch(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.URL.EscapedPath() != "/offers/item%2F1" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.EscapedPath())
		}
		_, _ = io.WriteString(w, strings.Replace(validA, "item-1", "item/1", 1))
	}))
	defer server.Close()

	source := makeSource(t, server.Client(), time.Second, server.URL+"/offers/{productId}")
	if source.ID() != "provider-a" {
		t.Fatalf("unexpected source ID: %q", source.ID())
	}
	result, err := source.Fetch(t.Context(), domain.Product{ID: "item/1"})
	if err != nil || result.Attempts != 1 || len(result.Offers) != 1 || requests.Load() != 1 {
		t.Fatalf("unexpected result: %+v, %v, requests=%d", result, err, requests.Load())
	}
}

func TestHTTPSourceDecodeErrorKeepsAttempts(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = io.WriteString(w, "{")
	}))
	defer server.Close()

	source := makeSource(t, server.Client(), time.Second, server.URL+"/offers/{productId}")
	result, err := source.Fetch(t.Context(), domain.Product{ID: "item-1"})
	var sourceErr *app.SourceError
	if !errors.As(err, &sourceErr) || sourceErr.Category != "decode" ||
		result.Attempts != 1 || result.Offers != nil || requests.Load() != 1 {
		t.Fatalf("unexpected result: %+v, %v, requests=%d", result, err, requests.Load())
	}
}

func TestHTTPSourceRejectsInvalidDecoderOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, validA)
	}))
	defer server.Close()
	endpoint, err := httpclient.ParseEndpoint(server.URL + "/{productId}")
	if err != nil {
		t.Fatal(err)
	}
	client, err := httpclient.New(server.Client(), time.Second, 0)
	if err != nil {
		t.Fatal(err)
	}
	decoder := func(_ []byte, _, _ string) ([]domain.Offer, error) {
		return []domain.Offer{{ProductID: "other"}}, nil
	}
	source, err := NewHTTPSource("provider-a", endpoint, decoder, client)
	if err != nil {
		t.Fatal(err)
	}
	result, err := source.Fetch(t.Context(), domain.Product{ID: "item-1"})
	var sourceErr *app.SourceError
	if !errors.As(err, &sourceErr) || sourceErr.Category != "decode" || result.Offers != nil || result.Attempts != 1 {
		t.Fatalf("unexpected result: %+v, %v", result, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestHTTPSourceTransportError(t *testing.T) {
	networkErr := errors.New("network failure")
	client := &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return nil, networkErr
	})}
	source := makeSource(t, client, time.Second, "http://example.test/offers/{productId}")
	result, err := source.Fetch(t.Context(), domain.Product{ID: "item-1"})
	var sourceErr *app.SourceError
	if !errors.As(err, &sourceErr) || sourceErr.Category != "connection" ||
		!errors.Is(err, networkErr) || result.Attempts != 1 {
		t.Fatalf("unexpected result: %+v, %v", result, err)
	}
}

func TestHTTPSourceStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	source := makeSource(t, server.Client(), time.Second, server.URL+"/{productId}")
	result, err := source.Fetch(t.Context(), domain.Product{ID: "item-1"})
	var sourceErr *app.SourceError
	var statusErr *httpclient.StatusError
	if !errors.As(err, &sourceErr) || sourceErr.Category != "http_status" ||
		sourceErr.HTTPStatus != http.StatusTooManyRequests || !errors.As(err, &statusErr) || result.Attempts != 1 {
		t.Fatalf("unexpected result: %+v, %v", result, err)
	}
}

func TestHTTPSourceTimeoutAndCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	source := makeSource(t, server.Client(), 20*time.Millisecond, server.URL+"/{productId}")
	result, err := source.Fetch(t.Context(), domain.Product{ID: "item-1"})
	var sourceErr *app.SourceError
	if !errors.As(err, &sourceErr) || sourceErr.Category != "timeout" ||
		!errors.Is(err, context.DeadlineExceeded) || result.Attempts != 1 {
		t.Fatalf("unexpected timeout: %+v, %v", result, err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	result, err = source.Fetch(ctx, domain.Product{ID: "item-1"})
	if !errors.As(err, &sourceErr) || sourceErr.Category != "canceled" ||
		!errors.Is(err, context.Canceled) || result.Attempts != 0 {
		t.Fatalf("unexpected cancellation: %+v, %v", result, err)
	}
}

func TestNewHTTPSourceRejectsInvalidDependencies(t *testing.T) {
	endpoint, err := httpclient.ParseEndpoint("http://example.test/{productId}")
	if err != nil {
		t.Fatal(err)
	}
	client, err := httpclient.New(http.DefaultClient, time.Second, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		id       string
		endpoint httpclient.Endpoint
		decoder  Decoder
		client   *httpclient.Client
	}{
		{"empty ID", "", endpoint, DecodeA, client},
		{"empty endpoint", "provider-a", httpclient.Endpoint{}, DecodeA, client},
		{"nil decoder", "provider-a", endpoint, nil, client},
		{"nil client", "provider-a", endpoint, DecodeA, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if source, err := NewHTTPSource(tc.id, tc.endpoint, tc.decoder, tc.client); err == nil {
				t.Fatalf("accepted invalid source: %+v", source)
			}
		})
	}
}

func TestHTTPSourceInvalidProductID(t *testing.T) {
	source := makeSource(t, http.DefaultClient, time.Second, "http://example.test/{productId}")
	result, err := source.Fetch(t.Context(), domain.Product{ID: ""})
	var sourceErr *app.SourceError
	if !errors.As(err, &sourceErr) || sourceErr.Category != "endpoint" || result.Attempts != 0 {
		t.Fatalf("unexpected result: %+v, %v", result, err)
	}
	if !strings.Contains(fmt.Sprint(err), "product ID") {
		t.Fatalf("missing cause: %v", err)
	}
}
