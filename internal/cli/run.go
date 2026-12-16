package cli

import (
	"bytes"
	"context"
	"dealradar/internal/app"
	"dealradar/internal/config"
	"dealradar/internal/domain"
	"dealradar/internal/httpclient"
	"dealradar/internal/provider"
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
	if cfg.RetryCount != 0 || len(cfg.Providers) != 1 || cfg.Providers[0].Adapter != "a" {
		_, _ = fmt.Fprintln(stderr, "configuration requires one Provider A and retryCount 0")
		return 2
	}
	product, err := cfg.Product(opts.productID)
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
	source, err := provider.NewHTTPSource(cfg.Providers[0].ID, cfg.Providers[0].Endpoint, provider.DecodeA, client)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	service, err := app.NewService([]app.Source{source}, time.Now)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	result, err := service.Check(ctx, []domain.Product{product})
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if err := report.WriteText(stdout, result); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if result.Status == app.StatusFailed {
		return 1
	}
	return 0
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
