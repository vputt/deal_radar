package cli

import (
	"context"
	"dealradar/internal/domain"
	"dealradar/internal/report"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/net/netutil"
)

const checkTimeout = time.Minute

func (r runner) handler(logger *log.Logger) http.Handler {
	busy := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /check", func(w http.ResponseWriter, req *http.Request) {
		q, err := url.ParseQuery(req.URL.RawQuery)
		one := len(q["product"]) == 1
		all := len(q["all"]) == 1 && q.Get("all") == "true"
		if err != nil || len(q) != 1 || req.ContentLength != 0 || (!one && !all) {
			http.Error(w, "use ?product=ID or ?all=true without a body", http.StatusBadRequest)
			return
		}
		products := r.cfg.Products
		if one {
			product, productErr := r.cfg.Product(q.Get("product"))
			if productErr != nil {
				http.Error(w, "unknown product", http.StatusBadRequest)
				return
			}
			products = []domain.Product{product}
		}
		// Только одна проверка может читать и обновлять общую историю
		select {
		case busy <- struct{}{}:
			defer func() { <-busy }()
		default:
			http.Error(w, "check already running", http.StatusTooManyRequests)
			return
		}
		ctx, cancel := context.WithTimeout(req.Context(), checkTimeout)
		defer cancel()
		result, checkErr := r.check(ctx, products)
		if req.Context().Err() != nil {
			return
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			http.Error(w, "check timed out", http.StatusGatewayTimeout)
			return
		}
		if checkErr != nil {
			logger.Printf("check: %v", checkErr)
			http.Error(w, "check failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if writeErr := report.WriteJSON(w, result); writeErr != nil {
			logger.Printf("write report: %v", writeErr)
		}
	})
	return http.NewCrossOriginProtection().Handler(mux)
}

func (r runner) serve(ctx context.Context, stderr io.Writer) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", r.opts.listen)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	logger := log.New(stderr, "", 0)
	srv := &http.Server{
		Handler: r.handler(logger), ErrorLog: logger,
		BaseContext: func(net.Listener) context.Context { return ctx },
		ReadTimeout: 5 * time.Second, WriteTimeout: checkTimeout + 5*time.Second,
		IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	logger.Printf("deal radar listening on http://%s", ln.Addr())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(netutil.LimitListener(ln, 32)) }()
	select {
	case err = <-done:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err = srv.Shutdown(stop)
	if err != nil {
		err = errors.Join(err, srv.Close())
	}
	if serveErr := <-done; !errors.Is(serveErr, http.ErrServerClosed) {
		return errors.Join(err, serveErr)
	}
	return err
}
