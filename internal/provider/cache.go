package provider

import (
	"container/list"
	"context"
	"dealradar/internal/app"
	"dealradar/internal/domain"
	"slices"
	"sync"
	"time"
)

// Один лимит на все источники, размер каждого ответа ограничен HTTP-клиентом
const maxCachedResponses = 32

type cacheKey struct{ provider, product string }

type cacheEntry struct {
	key    cacheKey
	at     time.Time
	offers []domain.Offer
}

type cache struct {
	mu      sync.Mutex
	ttl     time.Duration
	recent  list.List
	entries map[cacheKey]*list.Element
}

type cachedSource struct {
	app.Source
	cache *cache
}

// WithCache объединяет источники одной конфигурации в общий кэш
func WithCache(sources []app.Source, ttl time.Duration) []app.Source {
	if ttl <= 0 {
		return sources
	}
	c := &cache{ttl: ttl, entries: make(map[cacheKey]*list.Element)}
	wrapped := make([]app.Source, len(sources))
	for i, source := range sources {
		wrapped[i] = cachedSource{Source: source, cache: c}
	}
	return wrapped
}

func (s cachedSource) Fetch(ctx context.Context, product domain.Product) (app.FetchResult, error) {
	if err := ctx.Err(); err != nil {
		return app.FetchResult{}, err
	}
	key := cacheKey{s.ID(), product.ID}
	if entry, ok := s.cache.get(key); ok {
		at := entry.at.UTC()
		return app.FetchResult{Offers: slices.Clone(entry.offers), CachedAt: &at}, nil
	}
	result, err := s.Source.Fetch(ctx, product)
	if err == nil && ctx.Err() == nil {
		s.cache.put(cacheEntry{key: key, at: time.Now(), offers: slices.Clone(result.Offers)})
	}
	return result, err
}

func (c *cache) get(key cacheKey) (cacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	elem := c.entries[key]
	if elem == nil {
		return cacheEntry{}, false
	}
	entry := elem.Value.(cacheEntry)
	if time.Since(entry.at) >= c.ttl {
		c.recent.Remove(elem)
		delete(c.entries, key)
		return cacheEntry{}, false
	}
	c.recent.MoveToFront(elem)
	return entry, true
}

func (c *cache) put(entry cacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if old := c.entries[entry.key]; old != nil {
		c.recent.Remove(old)
	}
	c.entries[entry.key] = c.recent.PushFront(entry)
	if len(c.entries) > maxCachedResponses {
		old := c.recent.Remove(c.recent.Back()).(cacheEntry)
		delete(c.entries, old.key)
	}
}
