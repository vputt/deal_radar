package app

import (
	"dealradar/internal/domain"
	"time"
)

// NowFunc возвращает время проверки
type NowFunc func() time.Time

// Status описывает результат обработки ответов провайдеров
type Status string

const (
	// StatusOK означает что все провайдеры ответили корректно
	StatusOK Status = "OK"
	// StatusPartial означает что часть провайдеров ответила с ошибкой
	StatusPartial Status = "PARTIAL"
	// StatusFailed означает что ни один провайдер не ответил корректно
	StatusFailed Status = "FAILED"
)

// ProviderResult хранит результат обращения к одному провайдеру
type ProviderResult struct {
	ProductID  string
	ProviderID string
	Attempts   int
	CachedAt   *time.Time
	Err        error
}

// ProductResult хранит предложения и лучший оффер одного товара
type ProductResult struct {
	Product   domain.Product
	Offers    []domain.Offer
	BestOffer *domain.Offer
	Alerts    []Alert
	Trend     *PriceTrend
	Prices    []int64
	Providers []ProviderResult
	Status    Status
}

// RunResult хранит результаты одного запуска
type RunResult struct {
	GeneratedAt time.Time
	Products    []ProductResult
	Status      Status
}
