package httpclient

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"
)

// IsTimeout распознаёт таймаут контекста и сетевой операции
func IsTimeout(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) && netErr.Timeout()
}

func shouldRetry(err error) bool {
	if errors.Is(err, ErrCloseResponse) || errors.Is(err, ErrResponseTooLarge) {
		return false
	}
	var statusErr *StatusError
	if errors.As(err, &statusErr) {
		return statusErr.StatusCode == http.StatusTooManyRequests || statusErr.StatusCode >= http.StatusInternalServerError && statusErr.StatusCode <= 599
	}
	if IsTimeout(err) {
		return true
	}
	if errors.Is(err, ErrReadResponse) {
		return false
	}
	var opErr *net.OpError
	return errors.As(err, &opErr)
}

func retryPause(err error, attempt int) time.Duration {
	var status *StatusError
	if !errors.As(err, &status) {
		return retryDelay
	}
	if status.StatusCode >= http.StatusInternalServerError {
		// Ограничиваем рост паузы и исключаем переполнение при сдвиге
		return retryDelay << min(attempt-1, 6)
	}
	if status.StatusCode == http.StatusTooManyRequests {
		if seconds, parseErr := strconv.ParseUint(status.retryAfter, 10, 32); parseErr == nil {
			return time.Duration(seconds) * time.Second
		}
		if at, parseErr := http.ParseTime(status.retryAfter); parseErr == nil {
			return max(0, time.Until(at))
		}
	}
	return retryDelay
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
