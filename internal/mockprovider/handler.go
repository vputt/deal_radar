// Package mockprovider содержит локальные HTTP-ответы поставщиков
package mockprovider

import (
	"encoding/json"
	"log"
	"net/http"
)

// NewHandler создаёт HTTP-обработчик локального провайдера
func NewHandler() http.Handler {
	offers := providerAOffers()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /provider-a/{productId}", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		productID := r.PathValue("productId")
		offer, ok := offers[productID]
		if !ok {
			http.NotFound(w, r)
			return
		}
		offer.ProductID = productID
		body, err := json.Marshal(offer)
		if err != nil {
			http.Error(w, "cannot encode provider response", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write(body); err != nil { //nolint:gosec // тело формируется из фиксированных данных mock-сервера
			log.Printf("write mock provider response: %v", err)
		}
	})
	return mux
}
