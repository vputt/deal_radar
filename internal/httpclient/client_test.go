package httpclient

import (
	"context"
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

func testClient(t *testing.T, client *http.Client, timeout time.Duration) *Client {
	t.Helper()
	result, err := New(client, timeout, 0)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestGetSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/offers/42" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"price":42}`)
	}))
	defer server.Close()

	client := NewHTTPClient()
	defer client.CloseIdleConnections()
	response, err := testClient(t, client, time.Second).Get(t.Context(), server.URL+"/offers/42")
	if err != nil {
		t.Fatal(err)
	}
	if response.Attempts != 1 || string(response.Body) != `{"price":42}` {
		t.Fatalf("unexpected response: %+v", response)
	}
}

func TestGetStatus(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusTooManyRequests, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				w.WriteHeader(status)
			}))
			defer server.Close()
			response, err := testClient(t, server.Client(), time.Second).Get(t.Context(), server.URL)
			var statusErr *StatusError
			if !errors.As(err, &statusErr) || statusErr.StatusCode != status {
				t.Fatalf("expected status %d, got %v", status, err)
			}
			if response.Attempts != 1 || requests.Load() != 1 {
				t.Fatalf("unexpected attempts: response=%d server=%d", response.Attempts, requests.Load())
			}
		})
	}
}

func TestGetDoesNotFollowRedirect(t *testing.T) {
	var targetRequests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		targetRequests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redirect.Close()

	httpClient := NewHTTPClient()
	defer httpClient.CloseIdleConnections()
	response, err := testClient(t, httpClient, time.Second).Get(t.Context(), redirect.URL)
	var statusErr *StatusError
	if !errors.As(err, &statusErr) || statusErr.StatusCode != http.StatusFound {
		t.Fatalf("expected redirect status, got %v", err)
	}
	if response.Attempts != 1 || targetRequests.Load() != 0 {
		t.Fatalf("followed redirect: response=%d target=%d", response.Attempts, targetRequests.Load())
	}
}

func TestGetBodyLimit(t *testing.T) {
	for _, size := range []int{maxResponseBytes, maxResponseBytes + 1} {
		t.Run(fmt.Sprintf("size_%d", size), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, strings.Repeat("x", size))
			}))
			defer server.Close()
			response, err := testClient(t, server.Client(), time.Second).Get(t.Context(), server.URL)
			if size == maxResponseBytes {
				if err != nil || len(response.Body) != size {
					t.Fatalf("boundary response: len=%d err=%v", len(response.Body), err)
				}
			} else if !errors.Is(err, ErrResponseTooLarge) || response.Attempts != 1 {
				t.Fatalf("oversized response: %+v, %v", response, err)
			}
		})
	}
}

func TestGetTimeout(t *testing.T) {
	for _, phase := range []string{"headers", "body"} {
		t.Run(phase, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if phase == "body" {
					_, _ = io.WriteString(w, "first")
					w.(http.Flusher).Flush()
				}
				<-r.Context().Done()
			}))
			defer server.Close()
			response, err := testClient(t, server.Client(), 20*time.Millisecond).Get(t.Context(), server.URL)
			if !errors.Is(err, context.DeadlineExceeded) || response.Attempts != 1 {
				t.Fatalf("expected deadline, got %+v, %v", response, err)
			}
		})
	}
}

func TestGetCanceledParent(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	response, err := testClient(t, server.Client(), time.Second).Get(ctx, server.URL)
	if !errors.Is(err, context.Canceled) || response.Attempts != 0 || requests.Load() != 0 {
		t.Fatalf("unexpected canceled response: %+v, %v, requests=%d", response, err, requests.Load())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type observedBody struct {
	readErr  error
	closeErr error
	closed   bool
}

func (b *observedBody) Read(_ []byte) (int, error) { return 0, b.readErr }
func (b *observedBody) Close() error {
	b.closed = true
	return b.closeErr
}

func TestGetClosesBodyAndPreservesErrors(t *testing.T) {
	readFailure := errors.New("read failed")
	closeFailure := errors.New("close failed")
	for _, tc := range []struct {
		name    string
		status  int
		readErr error
		want    error
	}{
		{name: "success", status: http.StatusOK, readErr: io.EOF, want: closeFailure},
		{name: "status", status: http.StatusBadRequest, want: closeFailure},
		{name: "read and close", status: http.StatusOK, readErr: readFailure, want: readFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &observedBody{readErr: tc.readErr, closeErr: closeFailure}
			transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: body}, nil
			})
			response, err := testClient(t, &http.Client{Transport: transport}, time.Second).Get(t.Context(), "http://example.test")
			if !body.closed || response.Attempts != 1 || !errors.Is(err, tc.want) || !errors.Is(err, closeFailure) {
				t.Fatalf("body=%+v response=%+v err=%v", body, response, err)
			}
			if !errors.Is(err, ErrCloseResponse) {
				t.Fatalf("missing close category: %v", err)
			}
			if errors.Is(tc.readErr, readFailure) && !errors.Is(err, ErrReadResponse) {
				t.Fatalf("missing read category: %v", err)
			}
		})
	}
}

func TestNewRejectsInvalidArguments(t *testing.T) {
	if _, err := New(nil, time.Second, 0); err == nil {
		t.Fatal("nil client accepted")
	}
	for _, timeout := range []time.Duration{0, -time.Second} {
		if _, err := New(http.DefaultClient, timeout, 0); err == nil {
			t.Fatalf("timeout %s accepted", timeout)
		}
	}
}
