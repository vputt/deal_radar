package report

import (
	"dealradar/internal/app"
	"dealradar/internal/domain"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

type providerRow struct {
	ProductID  string     `json:"productId"`
	ProviderID string     `json:"providerId"`
	Attempts   int        `json:"attempts"`
	CachedAt   *time.Time `json:"cachedAt,omitempty"`
	Status     string     `json:"status"`
}

type providerError struct {
	providerRow
	Category   string `json:"category"`
	HTTPStatus int    `json:"httpStatus,omitempty"`
	Message    string `json:"message"`
}

type jsonReport struct {
	GeneratedAt     string                     `json:"generatedAt"`
	Status          app.Status                 `json:"status"`
	Products        []domain.Product           `json:"products"`
	ProductStatuses map[string]app.Status      `json:"productStatuses"`
	Offers          []domain.Offer             `json:"offers"`
	BestOffer       map[string]*domain.Offer   `json:"bestOffer"`
	Alerts          []app.Alert                `json:"alerts"`
	Trends          map[string]*app.PriceTrend `json:"trends,omitempty"`
	ProviderErrors  []providerError            `json:"providerErrors"`
	ProviderResults []providerRow              `json:"providerResults"`
}

// WriteJSON записывает результаты всех выбранных товаров в один документ
func WriteJSON(w io.Writer, result app.RunResult) error {
	var offers, providers int
	for _, p := range result.Products {
		offers += len(p.Offers)
		providers += len(p.Providers)
	}
	out := jsonReport{
		GeneratedAt: result.GeneratedAt.UTC().Format(time.RFC3339), Status: result.Status,
		Products: make([]domain.Product, 0, len(result.Products)), ProductStatuses: make(map[string]app.Status, len(result.Products)),
		BestOffer: make(map[string]*domain.Offer, len(result.Products)), Offers: make([]domain.Offer, 0, offers), Alerts: []app.Alert{},
		ProviderResults: make([]providerRow, 0, providers), ProviderErrors: []providerError{},
	}
	for _, p := range result.Products {
		id := p.Product.ID
		out.Products = append(out.Products, p.Product)
		out.ProductStatuses[id] = p.Status
		out.BestOffer[id] = p.BestOffer
		if p.Trend != nil {
			if out.Trends == nil {
				out.Trends = make(map[string]*app.PriceTrend)
			}
			out.Trends[id] = p.Trend
		}
		out.Offers = append(out.Offers, p.Offers...)
		out.Alerts = append(out.Alerts, p.Alerts...)
		for _, pr := range p.Providers {
			row := providerRow{ProductID: id, ProviderID: pr.ProviderID, Attempts: pr.Attempts, CachedAt: pr.CachedAt, Status: "OK"}
			if pr.Err != nil {
				row.Status = "ERROR"
				category, status, message := errorDetails(pr.Err)
				out.ProviderErrors = append(out.ProviderErrors, providerError{providerRow: row, Category: category, HTTPStatus: status, Message: message})
			}
			out.ProviderResults = append(out.ProviderResults, row)
		}
	}
	if err := json.NewEncoder(w).Encode(out); err != nil {
		return fmt.Errorf("write JSON report: %w", err)
	}
	return nil
}
