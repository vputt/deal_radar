package cli

import (
	"context"
	"dealradar/internal/app"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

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
