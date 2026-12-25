package httpclient

import (
	"errors"
	"fmt"
)

var (
	// ErrResponseTooLarge означает превышение допустимого размера ответа
	ErrResponseTooLarge = errors.New("HTTP response is too large")
	// ErrReadResponse означает ошибку чтения тела ответа
	ErrReadResponse = errors.New("read HTTP response")
	// ErrCloseResponse означает ошибку закрытия тела ответа
	ErrCloseResponse = errors.New("close HTTP response")
)

// StatusError сохраняет код ответа для обработки вызывающим кодом
type StatusError struct {
	StatusCode int
	retryAfter string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("unexpected HTTP status: %d", e.StatusCode)
}
