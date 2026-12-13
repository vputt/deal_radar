package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
)

func testListener(t *testing.T) net.Listener {
	t.Helper()
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return listener
}

func TestRunShutdown(t *testing.T) {
	listener := testListener(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, listener, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
	}()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+listener.Addr().String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: time.Second}
	response, err := client.Do(request) //nolint:bodyclose // тело закрывается сразу после проверки
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusNoContent {
		t.Errorf("unexpected status: %d", response.StatusCode)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("graceful shutdown: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not stop")
	}
}

func TestRunServeError(t *testing.T) {
	listener := testListener(t)
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	err := run(t.Context(), listener, http.NewServeMux())
	if !errors.Is(err, net.ErrClosed) {
		t.Fatalf("expected closed listener error, got %v", err)
	}
}

func TestRunShutdownTimeout(t *testing.T) {
	listener := testListener(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- runWithShutdownTimeout(ctx, listener, http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
			close(entered)
			<-release
		}), 100*time.Millisecond)
	}()

	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+listener.Addr().String(), nil)
		if err != nil {
			return
		}
		client := &http.Client{Timeout: time.Second}
		response, err := client.Do(request)
		if err == nil {
			_ = response.Body.Close()
		}
	}()
	defer func() {
		close(release)
		<-clientDone
	}()

	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("request did not reach handler")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected shutdown deadline, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not force close")
	}
}
