// Package report выводит результаты проверки товаров
package report

import (
	"dealradar/internal/app"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// WriteText записывает результат проверки в текстовом формате
func WriteText(w io.Writer, result app.RunResult) error {
	return writeReadable(w, result, false)
}

// WriteMarkdown записывает отчёт с заголовками и списками
func WriteMarkdown(w io.Writer, result app.RunResult) error {
	return writeReadable(w, result, true)
}

func writeReadable(w io.Writer, result app.RunResult, markdown bool) error {
	var writeErr error
	line := func(prefix, format string, args ...any) {
		if writeErr != nil {
			return
		}
		text := fmt.Sprintf(format, args...)
		if markdown {
			text = prefix + escapeMarkdown(text)
		}
		_, writeErr = fmt.Fprintln(w, text)
	}
	line("# ", "Проверка: %s", result.GeneratedAt.UTC().Format(time.RFC3339))
	line("- ", "Статус: %s", result.Status)
	for _, product := range result.Products {
		line("", "")
		line("## ", "Товар: %q (%q)", product.Product.Title, product.Product.ID)
		line("- ", "Статус: %s", product.Status)
		line("- ", "Валюта: %s", product.Product.Currency)
		if product.Trend != nil {
			line("- ", "Динамика: %s", trendText(product.Trend))
		}
		if target := product.Product.TargetPriceMinor; target != nil {
			line("- ", "Целевая цена: %d", *target)
		}
		for _, provider := range product.Providers {
			status := "OK"
			if provider.Err != nil {
				status = "ERROR"
			}
			line("- ", "Провайдер: %q, попыток: %d, %s", provider.ProviderID, provider.Attempts, status)
			if provider.Err != nil {
				category, _, message := errorDetails(provider.Err)
				line("- ", "Причина: %q (%s)", message, category)
			}
		}
		for _, offer := range product.Offers {
			line("- ", "Предложение: %q, %q, %d минимальных единиц %s, доступно: %t, доставка: %d дней, %q",
				offer.ProviderID, offer.Title, offer.Price.AmountMinor, offer.Price.Currency, offer.Available, offer.DeliveryDays, offer.URL)
		}
		for _, alert := range product.Alerts {
			line("- ", "Алерт: %s, %q, %d минимальных единиц %s", alert.Type, alert.ProviderID, alert.AmountMinor, alert.Currency)
		}
		if best := product.BestOffer; best != nil {
			line("- ", "Лучшее предложение: %q, %d минимальных единиц %s", best.ProviderID, best.Price.AmountMinor, best.Price.Currency)
		} else {
			line("- ", "Лучшее предложение: отсутствует")
		}
	}
	if writeErr != nil {
		return fmt.Errorf("write report: %w", writeErr)
	}
	return nil
}

func trendText(t *app.PriceTrend) string {
	if t.Count == 0 {
		return "нет данных за период"
	}
	return fmt.Sprintf("с %s, %d → %d (%+d), минимум %d, максимум %d, наблюдений %d",
		t.From.Format(time.RFC3339), t.First, t.Last, t.Change, t.Min, t.Max, t.Count)
}

func escapeMarkdown(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == '\n' || r == '\r':
			b.WriteByte(' ')
		case strings.ContainsRune("\\`*_{}[]<>()#+-.!|~&", r):
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func errorDetails(err error) (category string, status int, message string) {
	var sourceErr *app.SourceError
	if !errors.As(err, &sourceErr) || sourceErr == nil {
		return "unknown", 0, sourceMessage("")
	}
	message = sourceMessage(sourceErr.Category)
	if sourceErr.HTTPStatus != 0 {
		message = fmt.Sprintf("%s (HTTP %d)", message, sourceErr.HTTPStatus)
	}
	return sourceErr.Category, sourceErr.HTTPStatus, message
}

func sourceMessage(category string) string {
	switch category {
	case "circuit_open":
		return "запросы к провайдеру временно приостановлены"
	case "http_status":
		return "сервер провайдера вернул ошибку"
	case "timeout":
		return "истекло время ожидания провайдера"
	case "connection":
		return "не удалось подключиться к провайдеру"
	case "decode":
		return "неверный формат ответа провайдера"
	case "response_too_large":
		return "ответ провайдера слишком большой"
	case "read":
		return "не удалось прочитать ответ провайдера"
	case "close":
		return "не удалось закрыть ответ провайдера"
	case "endpoint":
		return "неверный адрес провайдера"
	case "canceled":
		return "запрос отменён"
	default:
		return "ошибка провайдера"
	}
}
