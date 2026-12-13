package app

import (
	"context"
	"dealradar/internal/domain"
	"fmt"
)

// Service собирает предложения источника и результат проверки товара
type Service struct {
	source Source
	now    NowFunc
}

// NewService создает сценарий проверки товара
func NewService(source Source, now NowFunc) (*Service, error) {
	if source == nil {
		return nil, fmt.Errorf("source is nil")
	}
	if now == nil {
		return nil, fmt.Errorf("time function is nil")
	}
	return &Service{source: source, now: now}, nil
}

// Check проверяет товары и возвращает результат запуска
func (s *Service) Check(ctx context.Context, products []domain.Product) (RunResult, error) {
	if ctx == nil {
		return RunResult{}, fmt.Errorf("context is nil")
	}
	if err := ctx.Err(); err != nil {
		return RunResult{}, err
	}
	if len(products) != 1 {
		return RunResult{}, fmt.Errorf("expected one product, got %d", len(products))
	}
	product := products[0]
	if err := product.Validate(); err != nil {
		return RunResult{}, fmt.Errorf("invalid product: %w", err)
	}

	generatedAt := s.now().UTC()
	fetched, fetchErr := s.source.Fetch(ctx, product)
	if err := ctx.Err(); err != nil {
		return RunResult{}, err
	}
	providerResult := ProviderResult{
		ProductID:  product.ID,
		ProviderID: s.source.ID(),
		Attempts:   fetched.Attempts,
		Err:        fetchErr,
	}
	productResult := ProductResult{
		Product:   product,
		Providers: []ProviderResult{providerResult},
	}
	if fetchErr != nil {
		productResult.Status = StatusFailed
		//nolint:nilerr // Ошибка источника сохранена в результате проверки
		return RunResult{
			GeneratedAt: generatedAt,
			Products:    []ProductResult{productResult},
			Status:      StatusFailed,
		}, nil
	}

	best, err := domain.SelectBest(product, fetched.Offers)
	if err != nil {
		return RunResult{}, fmt.Errorf("select best offer: %w", err)
	}
	productResult.Offers = fetched.Offers
	productResult.BestOffer = best
	productResult.Status = StatusOK
	return RunResult{
		GeneratedAt: generatedAt,
		Products:    []ProductResult{productResult},
		Status:      StatusOK,
	}, nil
}
