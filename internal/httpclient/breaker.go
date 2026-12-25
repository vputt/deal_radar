package httpclient

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"
)

// ErrCircuitOpen означает, что запрос к провайдеру временно запрещён
var ErrCircuitOpen = errors.New("provider circuit is open")

type breaker struct {
	mu              sync.Mutex
	limit, failures int
	pause           time.Duration
	until           time.Time
	probing         bool
	generation      uint64
}

// WithBreaker задаёт отдельный счётчик временных ошибок для провайдера
func (c Client) WithBreaker(limit int, pause time.Duration) *Client {
	if limit > 0 {
		c.breaker = &breaker{limit: limit, pause: pause}
	}
	return &c
}

func (b *breaker) allow() (uint64, bool) {
	if b == nil {
		return 0, true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.until.IsZero() {
		return b.generation, true
	}
	if b.probing || time.Now().Before(b.until) {
		return 0, false
	}
	b.probing = true
	return b.generation, true
}

func (b *breaker) record(ctx context.Context, generation uint64, err error) bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	// Ответы на запросы до блокировки не меняют результат пробы
	if generation != b.generation {
		return true
	}
	b.probing = false
	if ctx.Err() != nil {
		return false
	}
	if err == nil || !shouldRetry(err) {
		b.failures, b.until = 0, time.Time{}
		return false
	}
	if b.failures < b.limit {
		b.failures++
	}
	if b.failures < b.limit {
		return false
	}
	b.generation++
	pause := b.pause
	var status *StatusError
	if errors.As(err, &status) && status.StatusCode == http.StatusTooManyRequests && status.retryAfter != "" {
		pause = max(pause, retryPause(err, 1))
	}
	b.until = time.Now().Add(pause)
	return true
}
