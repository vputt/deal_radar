package provider

import (
	"context"
	"dealradar/internal/app"
	"dealradar/internal/domain"
	"dealradar/internal/httpclient"
	"fmt"
	"net/url"
	"strconv"
)

// SourceD получает страницы с тем же форматом предложений, что у B
type SourceD struct {
	ProviderID string
	Endpoint   httpclient.Endpoint
	Client     *httpclient.Client
}

// ID возвращает идентификатор провайдера
func (s SourceD) ID() string { return s.ProviderID }

// Fetch собирает все страницы или возвращает ошибку без неполных данных
func (s SourceD) Fetch(ctx context.Context, product domain.Product) (app.FetchResult, error) {
	var result app.FetchResult
	address, err := s.Endpoint.URL(product.ID)
	if err != nil {
		return result, &app.SourceError{Category: "endpoint", Cause: err}
	}
	u, err := url.Parse(address)
	if err != nil {
		return result, &app.SourceError{Category: "endpoint", Cause: err}
	}
	q := u.Query()
	remaining := 1 << 20
	var offers []domain.Offer
	for page := 1; page <= 100; page++ {
		q.Set("page", strconv.Itoa(page))
		u.RawQuery = q.Encode()
		response, getErr := s.Client.Get(ctx, u.String())
		result.Attempts += response.Attempts
		if getErr != nil {
			return result, classifyHTTPError(ctx, getErr)
		}
		remaining -= len(response.Body)
		if remaining < 0 {
			return result, classifyHTTPError(ctx, httpclient.ErrResponseTooLarge)
		}
		var data struct {
			responseB
			HasMore *bool `json:"hasMore"`
		}
		if decodeErr := decodeJSON(response.Body, &data); decodeErr != nil {
			return result, &app.SourceError{Category: "decode", Cause: decodeErr}
		}
		if data.HasMore == nil {
			return result, &app.SourceError{Category: "decode", Cause: fmt.Errorf("missing hasMore")}
		}
		items, itemErr := decodeOffers(data.Items, product.ID, s.ID(), itemB.offer)
		if itemErr != nil {
			return result, &app.SourceError{Category: "decode", Cause: itemErr}
		}
		offers = append(offers, items...)
		if !*data.HasMore {
			result.Offers = offers
			return result, nil
		}
	}
	return result, &app.SourceError{Category: "decode", Cause: fmt.Errorf("provider D exceeded 100 pages")}
}
