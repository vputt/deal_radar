package app

import (
	"context"
	"dealradar/internal/domain"
	"fmt"
	"sync"
)

const maxWorkers = 16

// Service собирает предложения источников и результат проверки товара
type Service struct {
	sources []Source
	now     NowFunc
}

// NewService создает сценарий проверки товара
func NewService(sources []Source, now NowFunc) (*Service, error) {
	if len(sources) == 0 {
		return nil, fmt.Errorf("sources are empty")
	}
	for index, source := range sources {
		if source == nil {
			return nil, fmt.Errorf("source %d is nil", index)
		}
	}
	if now == nil {
		return nil, fmt.Errorf("time function is nil")
	}
	return &Service{sources: append([]Source(nil), sources...), now: now}, nil
}

type sourceResult struct {
	index   int
	fetched FetchResult
	err     error
}

// Check проверяет товары и возвращает результат запуска
func (s *Service) Check(ctx context.Context, products []domain.Product) (RunResult, error) {
	if ctx == nil {
		return RunResult{}, fmt.Errorf("context is nil")
	}
	if err := ctx.Err(); err != nil {
		return RunResult{}, err
	}
	if len(products) == 0 {
		return RunResult{}, fmt.Errorf("products are empty")
	}
	for _, product := range products {
		if err := ctx.Err(); err != nil {
			return RunResult{}, err
		}
		if err := product.Validate(); err != nil {
			return RunResult{}, fmt.Errorf("invalid product %q: %w", product.ID, err)
		}
	}

	run := RunResult{GeneratedAt: s.now().UTC(), Products: make([]ProductResult, 0, len(products))}
	for index, product := range products {
		if err := ctx.Err(); err != nil {
			return RunResult{}, err
		}
		result, err := s.checkProduct(ctx, product)
		if err != nil {
			return RunResult{}, err
		}
		run.Products = append(run.Products, result)
		if index == 0 {
			run.Status = result.Status
		} else if run.Status != result.Status {
			run.Status = StatusPartial
		}
	}
	if err := ctx.Err(); err != nil {
		return RunResult{}, err
	}
	return run, nil
}

func (s *Service) checkProduct(ctx context.Context, product domain.Product) (ProductResult, error) {
	jobs := make(chan int)
	results := make(chan sourceResult)
	workers := min(len(s.sources), maxWorkers)
	var group sync.WaitGroup
	group.Add(workers + 1)
	for range workers {
		go func() {
			defer group.Done()
			for index := range jobs {
				if ctx.Err() != nil {
					return
				}
				fetched, err := s.sources[index].Fetch(ctx, product)
				select {
				case results <- sourceResult{index: index, fetched: fetched, err: err}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	go func() {
		defer group.Done()
		defer close(jobs)
		for index := range s.sources {
			select {
			case jobs <- index:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		group.Wait()
		close(results)
	}()

	ordered := make([]sourceResult, len(s.sources))
	for result := range results {
		ordered[result.index] = result
	}
	if err := ctx.Err(); err != nil {
		return ProductResult{}, err
	}
	productResult := ProductResult{Product: product, Providers: make([]ProviderResult, 0, len(s.sources))}
	successes := 0
	for index, result := range ordered {
		productResult.Providers = append(productResult.Providers, ProviderResult{
			ProductID: product.ID, ProviderID: s.sources[index].ID(),
			Attempts: result.fetched.Attempts, CachedAt: result.fetched.CachedAt, Err: result.err,
		})
		if result.err == nil {
			successes++
			productResult.Offers = append(productResult.Offers, result.fetched.Offers...)
		}
	}
	if successes > 0 {
		best, err := domain.SelectBest(product, productResult.Offers)
		if err != nil {
			return ProductResult{}, fmt.Errorf("select best offer: %w", err)
		}
		productResult.BestOffer = best
	}
	productResult.Status = StatusOK
	if successes == 0 {
		productResult.Status = StatusFailed
	} else if successes < len(s.sources) {
		productResult.Status = StatusPartial
	}
	return productResult, nil
}
