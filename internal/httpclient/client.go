package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const maxResponseBytes = 1 << 20

// Client выполняет HTTP-запросы с ограничением времени для каждой попытки
type Client struct {
	httpClient *http.Client
	timeout    time.Duration
}

// Response содержит тело ответа и число выполненных запросов
type Response struct {
	Body     []byte
	Attempts int
}

// New проверяет HTTP-клиент и время одной попытки
func New(client *http.Client, timeout time.Duration) (*Client, error) {
	if client == nil {
		return nil, fmt.Errorf("HTTP client is nil")
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("HTTP timeout must be positive")
	}
	return &Client{httpClient: client, timeout: timeout}, nil
}

// NewHTTPClient создаёт клиент с повторным использованием соединений и без переходов по redirect
func NewHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// Get выполняет один GET-запрос и ограничивает размер успешного ответа
func (c *Client) Get(ctx context.Context, address string) (Response, error) {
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
		err = errors.Join(&StatusError{StatusCode: response.StatusCode}, closeBody(response.Body))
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
