package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"
)

const (
	maxResponseBytes = 1 << 20
	retryDelay       = 100 * time.Millisecond
)

// Client выполняет HTTP-запросы с ограничением времени для каждой попытки
type Client struct {
	httpClient *http.Client
	timeout    time.Duration
	retryCount int
	wait       func(context.Context, time.Duration) error
	limit      func(context.Context) error
	breaker    *breaker
}

// Response содержит тело ответа и число выполненных запросов
type Response struct {
	Body     []byte
	Attempts int
}

// New проверяет HTTP-клиент, время попытки и число повторов
func New(client *http.Client, timeout time.Duration, retryCount int) (*Client, error) {
	if client == nil {
		return nil, fmt.Errorf("HTTP client is nil")
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("HTTP timeout must be positive")
	}
	if retryCount < 0 || retryCount == math.MaxInt {
		return nil, fmt.Errorf("invalid retryCount: %d", retryCount)
	}
	return &Client{httpClient: client, timeout: timeout, retryCount: retryCount, wait: waitRetry}, nil
}

// NewHTTPClient создает клиент с повторным использованием соединений и без переходов по redirect
func NewHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// WithInterval задаёт отдельный лимит провайдера с общим HTTP-транспортом
func (c Client) WithInterval(interval time.Duration) *Client {
	if interval > 0 {
		next := make(chan time.Time, 1)
		next <- time.Time{}
		c.limit = func(ctx context.Context) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case start := <-next:
				if delay := time.Until(start); delay > 0 {
					if err := waitRetry(ctx, delay); err != nil {
						next <- start
						return err
					}
				}
				next <- time.Now().Add(interval)
				return nil
			}
		}
	}
	return &c
}

// Get выполняет GET-запрос с повторами временных ошибок
func (c *Client) Get(ctx context.Context, address string) (Response, error) {
	var attempts int
	for {
		if err := ctx.Err(); err != nil {
			return Response{Attempts: attempts}, err
		}
		generation, allowed := c.breaker.allow()
		if !allowed {
			return Response{Attempts: attempts}, ErrCircuitOpen
		}
		if c.limit != nil {
			if err := c.limit(ctx); err != nil {
				c.breaker.record(ctx, generation, err)
				return Response{Attempts: attempts}, err
			}
		}
		result, err := c.getOnce(ctx, address)
		opened := c.breaker.record(ctx, generation, err)
		attempts += result.Attempts
		result.Attempts = attempts
		if err == nil {
			return result, nil
		}
		if parentErr := ctx.Err(); parentErr != nil {
			return Response{Attempts: attempts}, errors.Join(parentErr, err)
		}
		if opened || attempts > c.retryCount || !shouldRetry(err) {
			return Response{Attempts: attempts}, err
		}
		if waitErr := c.wait(ctx, retryPause(err, attempts)); waitErr != nil {
			return Response{Attempts: attempts}, waitErr
		}
	}
}

func (c *Client) getOnce(ctx context.Context, address string) (Response, error) {
	if parentErr := ctx.Err(); parentErr != nil {
		return Response{}, parentErr
	}

	attemptCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	request, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, address, nil)
	if err != nil {
		return Response{}, fmt.Errorf("create GET request: %w", err)
	}
	if parentErr := ctx.Err(); parentErr != nil {
		return Response{}, parentErr
	}

	result := Response{Attempts: 1}
	response, err := c.httpClient.Do(request) //nolint:bodyclose // тело закрывается в каждой ветке ниже
	if err != nil {
		if response != nil && response.Body != nil {
			err = errors.Join(err, closeBody(response.Body))
		}
		return result, requestError(ctx, attemptCtx, fmt.Errorf("GET request: %w", err))
	}

	if response.StatusCode != http.StatusOK {
		status := &StatusError{StatusCode: response.StatusCode, retryAfter: response.Header.Get("Retry-After")}
		err = errors.Join(status, closeBody(response.Body))
		return result, requestError(ctx, attemptCtx, err)
	}

	body, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if readErr != nil {
		readErr = fmt.Errorf("%w: %w", ErrReadResponse, readErr)
	}
	if len(body) > maxResponseBytes {
		readErr = errors.Join(readErr, ErrResponseTooLarge)
	}
	err = errors.Join(readErr, closeBody(response.Body))
	if err != nil {
		return result, requestError(ctx, attemptCtx, err)
	}
	if err := requestError(ctx, attemptCtx, nil); err != nil {
		return result, err
	}
	result.Body = body
	return result, nil
}

func closeBody(body io.ReadCloser) error {
	if err := body.Close(); err != nil {
		return fmt.Errorf("%w: %w", ErrCloseResponse, err)
	}
	return nil
}

func requestError(parent, attempt context.Context, err error) error {
	if parentErr := parent.Err(); parentErr != nil {
		return errors.Join(parentErr, err)
	}
	if attemptErr := attempt.Err(); attemptErr != nil {
		return errors.Join(attemptErr, err)
	}
	return err
}
