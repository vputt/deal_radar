package cli

import (
	"bytes"
	"context"
	"dealradar/internal/app"
	"dealradar/internal/config"
	"dealradar/internal/domain"
	"dealradar/internal/history"
	"dealradar/internal/httpclient"
	"dealradar/internal/provider"
	"dealradar/internal/report"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

const maxConfigBytes = 1 << 20

// Run выполняет проверку и возвращает код завершения
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	opts, err := parseFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	if ctx == nil {
		_, _ = fmt.Fprintln(stderr, "context is nil")
		return 1
	}
	cfg, err := loadConfig(opts.configPath)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	httpClient := httpclient.NewHTTPClient()
	defer httpClient.CloseIdleConnections()
	client, err := httpclient.New(httpClient, cfg.Timeout, cfg.RetryCount)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	sources, err := buildSources(cfg.Providers, client, opts.interval)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	r := runner{opts: opts, cfg: cfg, client: httpClient, sources: provider.WithCache(sources, opts.cacheTTL)}
	if opts.listen != "" {
		if serveErr := r.serve(ctx, stderr); serveErr != nil {
			_, _ = fmt.Fprintln(stderr, serveErr)
			return 1
		}
		return 0
	}
	products := cfg.Products
	if !opts.all {
		product, productErr := cfg.Product(opts.productID)
		if productErr != nil {
			_, _ = fmt.Fprintln(stderr, productErr)
			return 2
		}
		products = []domain.Product{product}
	}
	result, saveErr := r.check(ctx, products)
	if saveErr != nil {
		_, _ = fmt.Fprintln(stderr, saveErr)
	}
	if ctx.Err() != nil || len(result.Products) == 0 {
		return 1
	}
	if err := writeReport(opts, stdout, result); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if saveErr != nil || result.Status == app.StatusFailed {
		return 1
	}
	return 0
}

type runner struct {
	opts    options
	cfg     config.Config
	client  *http.Client
	sources []app.Source
}

func (r runner) check(ctx context.Context, products []domain.Product) (app.RunResult, error) {
	now := time.Now().UTC()
	var trends map[string]*app.PriceTrend
	var observe func(history.Entry)
	if r.opts.period > 0 {
		trends = make(map[string]*app.PriceTrend, len(products))
		for _, p := range products {
			trends[p.ID] = &app.PriceTrend{From: now.Add(-r.opts.period)}
		}
		observe = func(e history.Entry) {
			if !e.Time.After(now) {
				trends[e.ProductID].Add(e.Time, e.AmountMinor)
			}
		}
	}
	prices, err := history.Latest(ctx, r.opts.historyPath, products, observe)
	if err != nil {
		return app.RunResult{}, err
	}
	service, err := app.NewService(r.sources, func() time.Time { return now })
	if err != nil {
		return app.RunResult{}, err
	}
	result, err := service.Check(ctx, products)
	if err != nil {
		return app.RunResult{}, err
	}
	for i := range result.Products {
		p := &result.Products[i]
		p.Trend = trends[p.Product.ID]
		if p.Trend != nil && p.BestOffer != nil {
			p.Trend.Add(now, p.BestOffer.Price.AmountMinor)
		}
	}
	saveErr := saveObservations(ctx, r.opts, &result, prices)
	if saveErr == nil {
		saveErr = errors.Join(appendNotifications(ctx, r.opts.notifyPath, result.Products),
			sendWebhook(ctx, r.client, r.opts.webhook, r.cfg.Timeout, result.Products))
	}
	return result, saveErr
}

func writeReport(opts options, stdout io.Writer, result app.RunResult) error {
	write := report.WriteText
	switch opts.format {
	case "markdown":
		write = report.WriteMarkdown
	case "json":
		write = report.WriteJSON
	case "html":
		write = report.WriteHTML
	}
	if opts.outputPath == "" {
		return write(stdout, result)
	}
	file, err := os.OpenFile(opts.outputPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // Создаём новый файл по пути из флага
	if err != nil {
		return fmt.Errorf("create report: %w", err)
	}
	writeErr := write(file, result)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("save report: %w", errors.Join(err, os.Remove(opts.outputPath)))
	}
	return nil
}

func loadConfig(path string) (cfg config.Config, err error) {
	file, err := os.Open(path) //nolint:gosec // Путь к конфигурации явно передан пользователем через флаг
	if err != nil {
		return config.Config{}, fmt.Errorf("open config: %w", err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close config: %w", closeErr))
		}
	}()
	data, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil {
		return config.Config{}, fmt.Errorf("read config: %w", err)
	}
	if len(data) > maxConfigBytes {
		return config.Config{}, fmt.Errorf("config exceeds %d bytes", maxConfigBytes)
	}
	return config.Decode(bytes.NewReader(data))
}

func saveObservations(ctx context.Context, opts options, result *app.RunResult, prices map[history.Key]int64) error {
	var entries []history.Entry
	for i := range result.Products {
		if err := ctx.Err(); err != nil {
			return err
		}
		p := &result.Products[i]
		best := p.BestOffer
		if best == nil {
			continue
		}
		var previous *int64
		if amount, ok := prices[history.Key{ProductID: p.Product.ID, Currency: best.Price.Currency}]; ok {
			previous = &amount
		}
		p.Alerts = app.PriceAlerts(p.Product, best, previous)
		entries = append(entries, history.Entry{
			Time: result.GeneratedAt, ProductID: p.Product.ID,
			ProviderID: best.ProviderID, AmountMinor: best.Price.AmountMinor, Currency: best.Price.Currency,
		})
	}
	if err := history.Append(ctx, opts.historyPath, entries); err != nil {
		return fmt.Errorf("save history: %w", err)
	}
	if opts.notifyPath != "" && len(entries) > 0 {
		// После создания истории можно сравнить сами файлы
		if err := distinctPaths(opts.historyPath, opts.notifyPath); err != nil {
			return err
		}
	}
	return nil
}
