package cli

import (
	"bytes"
	"context"
	"dealradar/internal/app"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"
)

// sendWebhook отправляет алерты одним запросом без повторной доставки
func sendWebhook(ctx context.Context, client *http.Client, address string, timeout time.Duration, products []app.ProductResult) error {
	if address == "" {
		return nil
	}
	var body bytes.Buffer
	body.WriteByte('[')
	for _, p := range products {
		for _, alert := range p.Alerts {
			if err := ctx.Err(); err != nil {
				return err
			}
			data, err := json.Marshal(alert)
			if err != nil {
				return fmt.Errorf("encode webhook: %w", err)
			}
			if body.Len() > 1 {
				body.WriteByte(',')
			}
			if body.Len()+len(data)+1 > 1<<20 {
				return fmt.Errorf("webhook exceeds 1 MiB")
			}
			body.Write(data)
		}
	}
	if body.Len() == 1 {
		return nil
	}
	body.WriteByte(']')
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, &body)
	if err != nil {
		return fmt.Errorf("create webhook: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send webhook: %w", err)
	}
	closeErr := resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.Join(fmt.Errorf("webhook returned HTTP %d", resp.StatusCode), closeErr)
	}
	return closeErr
}

func appendNotifications(ctx context.Context, path string, products []app.ProductResult) (retErr error) {
	if path == "" {
		return nil
	}
	var encoder *json.Encoder
	for _, product := range products {
		for _, alert := range product.Alerts {
			if err := ctx.Err(); err != nil {
				return err
			}
			if encoder == nil {
				file, openErr := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // Путь задаётся флагом
				if openErr != nil {
					return fmt.Errorf("open notifications: %w", openErr)
				}
				defer func() { retErr = errors.Join(retErr, file.Close()) }()
				info, statErr := file.Stat()
				if statErr != nil {
					return statErr
				}
				if info.Size() > 0 {
					var last [1]byte
					if _, readErr := file.ReadAt(last[:], info.Size()-1); readErr != nil {
						return readErr
					}
					if last[0] != '\n' {
						if _, writeErr := file.WriteString("\n"); writeErr != nil {
							return writeErr
						}
					}
				}
				encoder = json.NewEncoder(file)
			}
			if writeErr := encoder.Encode(alert); writeErr != nil {
				return fmt.Errorf("append notification: %w", writeErr)
			}
		}
	}
	return nil
}
