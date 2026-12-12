package app

import "fmt"

// SourceError хранит категорию ошибки провайдера и исходную причину
type SourceError struct {
	Category   string
	HTTPStatus int
	Cause      error
}

// Error возвращает текст ошибки провайдера
func (e *SourceError) Error() string {
	if e == nil {
		return "provider error"
	}
	if e.HTTPStatus != 0 {
		return fmt.Sprintf("provider %s (HTTP %d): %v", e.Category, e.HTTPStatus, e.Cause)
	}
	return fmt.Sprintf("provider %s: %v", e.Category, e.Cause)
}

// Unwrap возвращает исходную ошибку HTTP или декодирования
func (e *SourceError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}
