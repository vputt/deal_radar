package cli

import (
	"bytes"
	"context"
	"dealradar/internal/app"
	"dealradar/internal/config"
	"dealradar/internal/domain"
	"dealradar/internal/history"
	"dealradar/internal/httpclient"
	"dealradar/internal/report"
	"errors"
	"flag"
	"fmt"
	"io"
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
	products := cfg.Products
	if !opts.all {
		product, productErr := cfg.Product(opts.productID)
		if productErr != nil {
			_, _ = fmt.Fprintln(stderr, productErr)
			return 2
		}
		products = []domain.Product{product}
	}
	prices, err := history.Latest(ctx, opts.historyPath, products)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	httpClient := httpclient.NewHTTPClient()
	defer httpClient.CloseIdleConnections()
	client, err := httpclient.New(httpClient, cfg.Timeout, cfg.RetryCount)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	sources, err := buildSources(cfg.Providers, client)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	service, err := app.NewService(sources, time.Now)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	result, err := service.Check(ctx, products)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	saveErr := saveObservations(ctx, opts, &result, prices)
	if saveErr != nil {
		_, _ = fmt.Fprintln(stderr, saveErr)
	}
	if ctx.Err() != nil {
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

func writeReport(opts options, stdout io.Writer, result app.RunResult) error {
	write := report.WriteText
	switch opts.format {
	case "markdown":
		write = report.WriteMarkdown
	case "json":
		write = report.WriteJSON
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
	return appendNotifications(ctx, opts.notifyPath, result.Products)
}
