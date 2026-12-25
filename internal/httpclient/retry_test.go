package httpclient

import (
	"context"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func retryClient(t *testing.T, client *http.Client, retries int) *Client {
	t.Helper()
	result, err := New(client, time.Second, retries)
	if err != nil {
		t.Fatal(err)
	}
	result.wait = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	return result
}

func TestRetryPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		statuses := []int{503, 500, 429, 429, 200}
		transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			resp := &http.Response{StatusCode: statuses[0], Header: make(http.Header), Body: http.NoBody}
			statuses = statuses[1:]
			if len(statuses) == 2 {
				resp.Header.Set("Retry-After", "3")
			} else if len(statuses) == 1 {
				resp.Header.Set("Retry-After", time.Now().UTC().Add(5*time.Second).Format(http.TimeFormat))
			}
			return resp, nil
		})
		client := retryClient(t, &http.Client{Transport: transport}, 4)
		delays := []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 3 * time.Second, 5 * time.Second}
		client.wait = func(_ context.Context, delay time.Duration) error {
			if len(delays) == 0 || delay != delays[0] {
				t.Fatalf("unexpected delay: %v", delay)
			}
			delays = delays[1:]
			return nil
		}
		resp, err := client.Get(t.Context(), "http://example.test")
		if err != nil || resp.Attempts != 5 || len(delays) != 0 {
			t.Fatalf("attempts=%d err=%v", resp.Attempts, err)
		}
	})
}

func TestBreaker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		code := http.StatusServiceUnavailable
		client := retryClient(t, &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: code, Body: http.NoBody}, nil
		})}, 3).WithBreaker(2, time.Minute)
		check := func(attempts int, blocked bool) {
			t.Helper()
			resp, err := client.Get(t.Context(), "http://example.test")
			if resp.Attempts != attempts || errors.Is(err, ErrCircuitOpen) != blocked || (err == nil) != (code == 200 && !blocked) {
				t.Fatalf("attempts=%d err=%v", resp.Attempts, err)
			}
		}
		check(2, false)
		check(0, true)
		time.Sleep(time.Minute)
		check(1, false)
		check(0, true)
		time.Sleep(time.Minute)
		code = http.StatusOK
		check(1, false)
		check(1, false)
	})
}

func TestIntervalIncludesRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return nil, context.DeadlineExceeded
		})
		client := retryClient(t, &http.Client{Transport: transport}, 1).WithInterval(time.Second)
		start := time.Now()
		result, err := client.Get(t.Context(), "http://example.test")
		if err == nil || result.Attempts != 2 || time.Since(start) != time.Second {
			t.Fatalf("attempts=%d elapsed=%v err=%v", result.Attempts, time.Since(start), err)
		}
	})
}

func TestGetRetryStatuses(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		wantCalls  int32
		wantWaits  int
		wantStatus int
	}{
		{name: "500 then 200", status: http.StatusInternalServerError, wantCalls: 2, wantWaits: 1},
		{name: "429 then 200", status: http.StatusTooManyRequests, wantCalls: 2, wantWaits: 1},
		{name: "400", status: http.StatusBadRequest, wantCalls: 1, wantStatus: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if calls.Add(1) == 1 {
					w.WriteHeader(tc.status)
					return
				}
				_, _ = io.WriteString(w, "ok")
			}))
			defer server.Close()
			client := retryClient(t, server.Client(), 2)
			waits := 0
			client.wait = func(ctx context.Context, _ time.Duration) error {
				waits++
				return ctx.Err()
			}
			response, err := client.Get(t.Context(), server.URL)
			if response.Attempts != int(tc.wantCalls) || calls.Load() != tc.wantCalls || waits != tc.wantWaits {
				t.Fatalf("response=%+v calls=%d waits=%d err=%v", response, calls.Load(), waits, err)
			}
			if tc.wantStatus == 0 {
				if err != nil || string(response.Body) != "ok" {
					t.Fatalf("response=%+v err=%v", response, err)
				}
			} else {
				var statusErr *StatusError
				if !errors.As(err, &statusErr) || statusErr.StatusCode != tc.wantStatus {
					t.Fatalf("expected HTTP %d, got %v", tc.wantStatus, err)
				}
			}
		})
	}
}

func TestGetRetryLimit(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	client := retryClient(t, server.Client(), 2)
	response, err := client.Get(t.Context(), server.URL)
	var statusErr *StatusError
	if response.Attempts != 3 || calls.Load() != 3 || !errors.As(err, &statusErr) || statusErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("response=%+v calls=%d err=%v", response, calls.Load(), err)
	}
}

func TestGetRetryConnectionAndTimeout(t *testing.T) {
	connectionFailure := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	var calls atomic.Int32
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			return nil, connectionFailure
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok")), Header: make(http.Header), Request: request}, nil
	})
	client := retryClient(t, &http.Client{Transport: transport}, 1)
	response, err := client.Get(t.Context(), "http://example.test")
	if err != nil || response.Attempts != 2 || string(response.Body) != "ok" || calls.Load() != 2 {
		t.Fatalf("connection retry: response=%+v calls=%d err=%v", response, calls.Load(), err)
	}

	calls.Store(0)
	client = retryClient(t, &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, context.DeadlineExceeded
	})}, 1)
	response, err = client.Get(t.Context(), "http://example.test")
	if !errors.Is(err, context.DeadlineExceeded) || response.Attempts != 2 || calls.Load() != 2 {
		t.Fatalf("timeout retry: response=%+v calls=%d err=%v", response, calls.Load(), err)
	}
}

func TestGetRetryTimeoutWhileReadingBody(t *testing.T) {
	var calls atomic.Int32
	firstBody := &observedBody{readErr: os.ErrDeadlineExceeded}
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			return &http.Response{StatusCode: http.StatusOK, Body: firstBody, Request: request}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok")), Request: request}, nil
	})
	response, err := retryClient(t, &http.Client{Transport: transport}, 1).Get(t.Context(), "http://example.test")
	if err != nil || response.Attempts != 2 || calls.Load() != 2 || string(response.Body) != "ok" || !firstBody.closed {
		t.Fatalf("response=%+v calls=%d err=%v", response, calls.Load(), err)
	}
}

func TestGetDoesNotRetryBodyErrors(t *testing.T) {
	readFailure := errors.New("read failed")
	closeFailure := errors.New("close failed")
	for _, tc := range []struct {
		name     string
		readErr  error
		closeErr error
		want     error
	}{
		{name: "read", readErr: readFailure, want: ErrReadResponse},
		{name: "close", readErr: io.EOF, closeErr: closeFailure, want: ErrCloseResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
				calls.Add(1)
				return &http.Response{StatusCode: http.StatusOK, Body: &observedBody{readErr: tc.readErr, closeErr: tc.closeErr}, Request: request}, nil
			})
			response, err := retryClient(t, &http.Client{Transport: transport}, 2).Get(t.Context(), "http://example.test")
			if response.Attempts != 1 || calls.Load() != 1 || !errors.Is(err, tc.want) {
				t.Fatalf("response=%+v calls=%d err=%v", response, calls.Load(), err)
			}
		})
	}
}

func TestGetCancelDuringRetryWait(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client := retryClient(t, server.Client(), 2)
	client.wait = func(ctx context.Context, delay time.Duration) error {
		cancel()
		return waitRetry(ctx, delay)
	}
	response, err := client.Get(ctx, server.URL)
	if !errors.Is(err, context.Canceled) || response.Attempts != 1 || calls.Load() != 1 {
		t.Fatalf("response=%+v calls=%d err=%v", response, calls.Load(), err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	client.wait = func(context.Context, time.Duration) error {
		cancel()
		return nil
	}
	response, err = client.Get(ctx, server.URL)
	if !errors.Is(err, context.Canceled) || response.Attempts != 1 || calls.Load() != 2 {
		t.Fatalf("canceled before next request: response=%+v calls=%d err=%v", response, calls.Load(), err)
	}
}

func TestNewRetryCount(t *testing.T) {
	for _, count := range []int{-1, math.MaxInt} {
		if _, err := New(http.DefaultClient, time.Second, count); err == nil {
			t.Fatalf("accepted retryCount %d", count)
		}
	}
}
