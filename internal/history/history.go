// Package history хранит наблюдения за лучшими ценами
package history

import (
	"bufio"
	"context"
	"dealradar/internal/domain"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Key связывает товар с валютой сравнения
type Key struct {
	ProductID string
	Currency  string
}

// Entry хранит одно наблюдение за лучшей ценой
type Entry struct {
	Time        time.Time `json:"time"`
	ProductID   string    `json:"productId"`
	AmountMinor int64     `json:"amountMinor"`
	Currency    string    `json:"currency"`
	ProviderID  string    `json:"providerId"`
}

const maxLine = 64 << 10

func (e Entry) validate() error {
	if e.Time.IsZero() || e.ProductID == "" || strings.TrimSpace(e.ProductID) != e.ProductID ||
		e.ProviderID == "" || strings.TrimSpace(e.ProviderID) != e.ProviderID {
		return fmt.Errorf("invalid history time or ID")
	}
	return (domain.Money{AmountMinor: e.AmountMinor, Currency: e.Currency}).Validate()
}

// Latest возвращает последние цены и передаёт выбранные записи для расчёта динамики
func Latest(ctx context.Context, path string, products []domain.Product, observe func(Entry)) (prices map[Key]int64, retErr error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.Open(path) //nolint:gosec // Путь задаёт вызывающий код
	if errors.Is(err, os.ErrNotExist) {
		return map[Key]int64{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open history: %w", err)
	}
	defer func() { retErr = errors.Join(retErr, file.Close()) }()
	wanted := make(map[Key]struct{}, len(products))
	for _, p := range products {
		wanted[Key{p.ID, p.Currency}] = struct{}{}
	}
	prices = make(map[Key]int64)
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, maxLine+2)
	line := 1
	for ; scanner.Scan(); line++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(scanner.Bytes()) > maxLine {
			return nil, fmt.Errorf("history line %d exceeds %d bytes", line, maxLine)
		}
		var row struct {
			Entry
			Amount *int64 `json:"amountMinor"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			return nil, fmt.Errorf("history line %d: %w", line, err)
		}
		if row.Amount == nil {
			return nil, fmt.Errorf("history line %d: missing amountMinor", line)
		}
		row.AmountMinor = *row.Amount
		if err := row.validate(); err != nil {
			return nil, fmt.Errorf("history line %d: %w", line, err)
		}
		key := Key{row.ProductID, row.Currency}
		if _, ok := wanted[key]; ok {
			prices[key] = *row.Amount
			if observe != nil {
				observe(row.Entry)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read history line %d: %w", line, err)
	}
	return prices, ctx.Err()
}

// Append добавляет наблюдения в конец файла
func Append(ctx context.Context, path string, entries []Entry) (retErr error) {
	if len(entries) == 0 {
		return ctx.Err()
	}
	for i, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := entry.validate(); err != nil {
			return fmt.Errorf("history entry %d: %w", i+1, err)
		}
		entry.Time = entry.Time.UTC()
		data, err := json.Marshal(entry)
		if err != nil {
			return fmt.Errorf("encode history entry %d: %w", i+1, err)
		}
		if len(data) > maxLine {
			return fmt.Errorf("history entry %d exceeds %d bytes", i+1, maxLine)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600) //nolint:gosec // Путь задаёт вызывающий код
	if err != nil {
		return fmt.Errorf("open history: %w", err)
	}
	defer func() { retErr = errors.Join(retErr, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() > 0 {
		var last [1]byte
		if _, err := file.ReadAt(last[:], info.Size()-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			if _, err := file.WriteString("\n"); err != nil {
				return err
			}
		}
	}
	encoder := json.NewEncoder(file)
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		entry.Time = entry.Time.UTC()
		if err := encoder.Encode(entry); err != nil {
			return fmt.Errorf("append history: %w", err)
		}
	}
	return nil
}
