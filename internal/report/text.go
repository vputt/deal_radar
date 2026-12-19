// Package report выводит результаты проверки товаров
package report

import (
	"dealradar/internal/app"
	"errors"
	"fmt"
	"io"
	"time"
)

// WriteText записывает результат проверки в текстовом формате
func WriteText(w io.Writer, result app.RunResult) error {
	if _, err := fmt.Fprintf(w, "Проверка: %s\nСтатус: %s\n", result.GeneratedAt.Format(time.RFC3339), result.Status); err != nil {
		return fmt.Errorf("write report header: %w", err)
	}
	for _, product := range result.Products {
		if _, err := fmt.Fprintf(w, "\nТовар: %q (%q)\nСтатус: %s\n", product.Product.Title, product.Product.ID, product.Status); err != nil {
			return fmt.Errorf("write product: %w", err)
		}
		for _, provider := range product.Providers {
			status := "OK"
			if provider.Err != nil {
				status = "ERROR"
			}
			if _, err := fmt.Fprintf(w, "Провайдер: %q, попыток: %d, %s\n", provider.ProviderID, provider.Attempts, status); err != nil {
				return fmt.Errorf("write provider: %w", err)
			}
			if provider.Err != nil {
				var sourceErr *app.SourceError
				message := provider.Err.Error()
				if errors.As(provider.Err, &sourceErr) {
					message = sourceMessage(sourceErr.Category)
					if sourceErr.HTTPStatus != 0 {
						message = fmt.Sprintf("%s (HTTP %d)", message, sourceErr.HTTPStatus)
					}
				}
				if _, err := fmt.Fprintf(w, "Причина: %q\n", message); err != nil {
					return fmt.Errorf("write provider error: %w", err)
				}
			}
		}
		for _, offer := range product.Offers {
			if _, err := fmt.Fprintf(w, "Предложение: %q, %q, %d минимальных единиц %s, доступно: %t, доставка: %d дней, %q\n",
				offer.ProviderID, offer.Title, offer.Price.AmountMinor, offer.Price.Currency, offer.Available, offer.DeliveryDays, offer.URL); err != nil {
				return fmt.Errorf("write offer: %w", err)
			}
		}
		for _, alert := range product.Alerts {
			if _, err := fmt.Fprintf(w, "Алерт: %s, %q, %d минимальных единиц %s\n", alert.Type, alert.ProviderID, alert.AmountMinor, alert.Currency); err != nil {
				return fmt.Errorf("write alert: %w", err)
			}
		}
		if product.BestOffer == nil {
			if _, err := fmt.Fprintln(w, "Лучшее предложение: отсутствует"); err != nil {
				return fmt.Errorf("write best offer: %w", err)
			}
			continue
		}
		best := product.BestOffer
		if _, err := fmt.Fprintf(w, "Лучшее предложение: %q, %d минимальных единиц %s\n", best.ProviderID, best.Price.AmountMinor, best.Price.Currency); err != nil {
			return fmt.Errorf("write best offer: %w", err)
		}
	}
	return nil
}

func sourceMessage(category string) string {
	switch category {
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
