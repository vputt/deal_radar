// Package app связывает получение предложений с выбором лучшей цены
package app

import (
	"context"
	"dealradar/internal/domain"
	"time"
)

// Source получает предложения одного провайдера
type Source interface {
	ID() string
	Fetch(ctx context.Context, product domain.Product) (FetchResult, error)
}

// FetchResult хранит предложения и число HTTP попыток
// Пустой список предложений при отсутствии ошибки означает успешный ответ
type FetchResult struct {
	Offers   []domain.Offer
	Attempts int
	CachedAt *time.Time
}
