// Package mockprovider содержит локальные HTTP-ответы поставщиков
package mockprovider

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	slowDelay     = 2 * time.Second
	maxRetryCases = 1024
)

type retryKey struct {
	providerID string
	productID  string
	caseID     string
}

// newRetryTracker запоминает последние сценарии и отмечает первый запрос каждого из них
func newRetryTracker(limit int) func(retryKey) bool {
	var mu sync.Mutex
	retried := make(map[retryKey]struct{})
	var order []retryKey
	oldest := 0
	return func(key retryKey) bool {
		mu.Lock()
		defer mu.Unlock()
		if _, seen := retried[key]; seen {
			return false
		}
		// Короткие ключи не должны удерживать в памяти весь URL
		key.productID = strings.Clone(key.productID)
		key.caseID = strings.Clone(key.caseID)
		if len(order) < limit {
			order = append(order, key)
		} else {
			delete(retried, order[oldest])
			order[oldest] = key
			oldest = (oldest + 1) % limit
		}
		retried[key] = struct{}{}
		return true
	}
}

// NewHandler создаёт HTTP-обработчик локального провайдера
func NewHandler() http.Handler {
	a, b, c := providerAOffers(), providerBOffers(), providerCOffers()
	firstRequest := newRetryTracker(maxRetryCases)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhook", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil || !json.Valid(body) {
			http.Error(w, "invalid webhook payload", http.StatusBadRequest)
			return
		}
		log.Printf("webhook: %s", body)
		w.WriteHeader(http.StatusNoContent)
	})
	for _, providerID := range []string{"provider-a", "provider-b", "provider-c", "provider-d"} {
		mux.HandleFunc("GET /"+providerID+"/{productId}", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				w.Header().Set("Allow", http.MethodGet)
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}

			productID := r.PathValue("productId")
			var response any
			var ok bool
			switch providerID {
			case "provider-a":
				response, ok = a[productID]
			case "provider-b":
				response, ok = b[productID]
			case "provider-c":
				response, ok = c[productID]
			case "provider-d":
				page := r.URL.Query().Get("page")
				if base, found := b[productID]; found && (page == "" || page == "1" || page == "2") {
					item := base.Items[0]
					item.Seller = providerID
					item.URL = strings.Replace(item.URL, "provider-b", providerID, 1)
					if page == "2" {
						item.Cost.Amount -= 10000
						item.Shipping.Days++
						item.URL += "?delivery=standard"
					}
					response, ok = responseD{Items: []itemB{item}, HasMore: page != "2"}, true
				}
			}
			if !ok {
				http.NotFound(w, r)
				return
			}

			switch r.URL.Query().Get("scenario") {
			case "":
			case "empty":
				switch providerID {
				case "provider-a":
					response = nil
				case "provider-b":
					response = responseB{Items: []itemB{}}
				case "provider-c":
					response = responseC{Offers: []offerC{}}
				case "provider-d":
					response = responseD{Items: []itemB{}}
				}
			case "invalid":
				w.Header().Set("Content-Type", "application/json")
				if _, err := w.Write([]byte("{")); err != nil { //nolint:gosec // Ответ содержит фиксированный поврежденный JSON
					log.Printf("write invalid mock response: %v", err)
				}
				return
			case "429":
				w.Header().Set("Retry-After", "1")
				http.Error(w, "too many requests", http.StatusTooManyRequests)
				return
			case "500":
				http.Error(w, "provider failure", http.StatusInternalServerError)
				return
			case "slow":
				timer := time.NewTimer(slowDelay)
				defer timer.Stop()
				select {
				case <-r.Context().Done():
					return
				case <-timer.C:
				}
				if r.Context().Err() != nil {
					return
				}
			case "retry":
				caseID := r.URL.Query().Get("caseId")
				if len(caseID) > 64 {
					http.Error(w, "caseId is too long", http.StatusBadRequest)
					return
				}
				key := retryKey{providerID: providerID, productID: productID, caseID: caseID}
				if firstRequest(key) {
					http.Error(w, "temporary provider failure", http.StatusInternalServerError)
					return
				}
			default:
				http.Error(w, "unknown scenario", http.StatusBadRequest)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(response); err != nil {
				log.Printf("encode mock provider response: %v", err)
			}
		})
	}
	return mux
}
