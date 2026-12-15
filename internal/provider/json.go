package provider

import (
	"encoding/json"
	"fmt"
)

func decodeJSON(body []byte, target any) error {
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("decode JSON response: %w", err)
	}
	return nil
}
