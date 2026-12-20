package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"golang.org/x/net/netutil"
)

const shutdownTimeout = 5 * time.Second

// run обслуживает запросы до отмены контекста и корректно останавливает сервер
// Контекст сообщает об остановке, listener уже слушает адрес, handler отвечает на запросы
func run(ctx context.Context, listener net.Listener, handler http.Handler) error {
	return runWithShutdownTimeout(ctx, listener, handler, shutdownTimeout)
}

func runWithShutdownTimeout(ctx context.Context, listener net.Listener, handler http.Handler, timeout time.Duration) error {
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       15 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.Serve(netutil.LimitListener(listener, 32))
	}()

	select {
	case err := <-serveErr:
		closeErr := server.Close()
		if closeErr != nil {
			closeErr = fmt.Errorf("close mock provider server: %w", closeErr)
		}
		return errors.Join(fmt.Errorf("serve mock provider: %w", err), closeErr)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	shutdownErr := server.Shutdown(shutdownCtx)
	var closeErr error
	if shutdownErr != nil {
		shutdownErr = fmt.Errorf("shutdown mock provider server: %w", shutdownErr)
		if err := server.Close(); err != nil {
			closeErr = fmt.Errorf("close mock provider server: %w", err)
		}
	}

	err := <-serveErr
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	} else if err != nil {
		err = fmt.Errorf("serve mock provider: %w", err)
	}
	return errors.Join(shutdownErr, closeErr, err)
}
