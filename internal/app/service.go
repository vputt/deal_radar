package app

import (
	"context"
	"dealradar/internal/domain"
	"fmt"
	"sync"
)

const (
	maxWorkers = 16
	// Ограничиваем накопленные данные до формирования отчета
	maxResultBytes = 64 << 20
	// Оценка полей одной записи с запасом, содержимое строк считаем отдельно
	recordBytes = 128
)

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

func (r sourceResult) estimatedBytes() int {
	if r.err != nil {
		return len(r.err.Error())
	}
	size := 0
	for _, offer := range r.fetched.Offers {
		size += recordBytes + len(offer.ProductID) + len(offer.ProviderID) +
			len(offer.Title) + len(offer.URL) + len(offer.Price.Currency)
	}
	return size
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
	// В отчете будет запись для каждой пары, даже если предложений нет
	if len(products) > maxResultBytes/recordBytes/len(s.sources) {
		return RunResult{}, fmt.Errorf("too many product and provider pairs for the report")
	}
	remaining := maxResultBytes - len(products)*len(s.sources)*recordBytes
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
		result, err := s.checkProduct(ctx, product, &remaining)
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

func (s *Service) checkProduct(ctx context.Context, product domain.Product, remaining *int) (ProductResult, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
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
	offerCount := 0
	for result := range results {
		if ctx.Err() != nil {
			continue
		}
		*remaining -= len(product.ID) + len(s.sources[result.index].ID()) + result.estimatedBytes()
		if *remaining < 0 {
			// Останавливаем запросы и дожидаемся завершения работников
			cancel()
			continue
		}
		offerCount += len(result.fetched.Offers)
		ordered[result.index] = result
	}
	if *remaining < 0 {
		return ProductResult{}, fmt.Errorf("estimated report data exceeds %d MiB", maxResultBytes>>20)
	}
	if err := ctx.Err(); err != nil {
		return ProductResult{}, err
	}
	productResult := ProductResult{Product: product, Providers: make([]ProviderResult, 0, len(s.sources))}
	if offerCount > 0 {
		productResult.Offers = make([]domain.Offer, 0, offerCount)
	}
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
