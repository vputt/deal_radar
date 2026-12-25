package provider

import (
	"context"
	"dealradar/internal/app"
	"dealradar/internal/domain"
	"dealradar/internal/httpclient"
	"errors"
	"fmt"
	"strings"
)

// Decoder преобразует тело ответа в предложения одного провайдера
type Decoder func(body []byte, productID, providerID string) ([]domain.Offer, error)

// HTTPSource получает предложения провайдера через HTTP
type HTTPSource struct {
	id       string
	endpoint httpclient.Endpoint
	decoder  Decoder
	client   *httpclient.Client
}

// NewHTTPSource проверяет зависимости источника
func NewHTTPSource(id string, endpoint httpclient.Endpoint, decoder Decoder, client *httpclient.Client) (*HTTPSource, error) {
	if id == "" || strings.TrimSpace(id) != id {
		return nil, fmt.Errorf("invalid provider ID: %q", id)
	}
	if _, err := endpoint.URL("check"); err != nil {
		return nil, fmt.Errorf("invalid provider endpoint: %w", err)
	}
	if decoder == nil {
		return nil, fmt.Errorf("provider decoder is nil")
	}
	if client == nil {
		return nil, fmt.Errorf("provider HTTP client is nil")
	}
	return &HTTPSource{id: id, endpoint: endpoint, decoder: decoder, client: client}, nil
}

// ID возвращает идентификатор провайдера
func (s *HTTPSource) ID() string { return s.id }

// Fetch запрашивает и проверяет предложения одного товара
func (s *HTTPSource) Fetch(ctx context.Context, product domain.Product) (app.FetchResult, error) {
	address, err := s.endpoint.URL(product.ID)
	if err != nil {
		return app.FetchResult{}, &app.SourceError{Category: "endpoint", Cause: err}
	}

	response, err := s.client.Get(ctx, address)
	result := app.FetchResult{Attempts: response.Attempts}
	if err != nil {
		return result, classifyHTTPError(ctx, err)
	}
	offers, err := s.decoder(response.Body, product.ID, s.id)
	if err != nil {
		return result, &app.SourceError{Category: "decode", Cause: err}
	}
	for _, offer := range offers {
		if err := offer.Validate(); err != nil {
			return result, &app.SourceError{Category: "decode", Cause: fmt.Errorf("invalid provider offer: %w", err)}
		}
		if offer.ProductID != product.ID || offer.ProviderID != s.id {
			return result, &app.SourceError{Category: "decode", Cause: fmt.Errorf("provider offer has unexpected product or provider ID")}
		}
	}
	result.Offers = offers
	return result, nil
}

func classifyHTTPError(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return &app.SourceError{Category: "canceled", Cause: errors.Join(ctxErr, err)}
	}
	var statusErr *httpclient.StatusError
	if errors.Is(err, httpclient.ErrCircuitOpen) {
		return &app.SourceError{Category: "circuit_open", Cause: err}
	}
	if errors.As(err, &statusErr) {
		return &app.SourceError{Category: "http_status", HTTPStatus: statusErr.StatusCode, Cause: err}
	}
	if httpclient.IsTimeout(err) {
		return &app.SourceError{Category: "timeout", Cause: err}
	}
	if errors.Is(err, httpclient.ErrResponseTooLarge) {
		return &app.SourceError{Category: "response_too_large", Cause: err}
	}
	if errors.Is(err, httpclient.ErrReadResponse) {
		return &app.SourceError{Category: "read", Cause: err}
	}
	if errors.Is(err, httpclient.ErrCloseResponse) {
		return &app.SourceError{Category: "close", Cause: err}
	}
	return &app.SourceError{Category: "connection", Cause: err}
}
