package httpclient

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

func shouldRetry(err error) bool {
	if errors.Is(err, ErrCloseResponse) || errors.Is(err, ErrResponseTooLarge) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	if errors.Is(err, ErrReadResponse) {
		return false
	}
	var statusErr *StatusError
	if errors.As(err, &statusErr) {
		return statusErr.StatusCode == http.StatusTooManyRequests || statusErr.StatusCode >= http.StatusInternalServerError && statusErr.StatusCode <= 599
	}
	var opErr *net.OpError
	return errors.As(err, &opErr)
}

func waitRetry(ctx context.Context, delay time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}
