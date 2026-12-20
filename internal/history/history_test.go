package history

import (
	"bytes"
	"context"
	"dealradar/internal/domain"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHistoryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.jsonl")
	ctx := t.Context()
	p := domain.Product{ID: "item", Currency: "RUB"}
	selected := []domain.Product{p}
	if prices, err := Latest(ctx, path, selected, nil); err != nil || len(prices) != 0 {
		t.Fatalf("missing file: %v, %v", prices, err)
	}
	first := Entry{Time: time.Now(), ProductID: p.ID, Currency: p.Currency, AmountMinor: 5, ProviderID: "shop"}
	raw, marshalErr := json.Marshal(first)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	last := first
	last.Time = first.Time.Add(-time.Hour)
	last.AmountMinor = 0
	otherCurrency, otherProduct := first, first
	otherCurrency.Currency = "USD"
	otherProduct.ProductID = "another"
	if err := Append(ctx, path, []Entry{last, otherCurrency, otherProduct}); err != nil {
		t.Fatal(err)
	}
	prices, err := Latest(ctx, path, selected, nil)
	price, ok := prices[Key{p.ID, p.Currency}]
	if err != nil || !ok || price != 0 || len(prices) != 1 {
		t.Fatalf("prices=%v err=%v", prices, err)
	}
	data, err := fs.ReadFile(os.DirFS(dir), "history.jsonl")
	if err != nil || !bytes.HasPrefix(data, append(raw, '\n')) || bytes.Count(data, []byte("\n")) != 4 {
		t.Fatalf("history changed unexpectedly: %q, %v", data, err)
	}
}

func TestLatestRejectsInvalidLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	for _, line := range []string{
		`{"time":"2026-01-01T00:00:00Z","productId":"item","currency":"RUB","providerId":"shop"}`,
		"{", strings.Repeat(" ", maxLine+1),
	} {
		if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Latest(t.Context(), path, nil, nil); err == nil || !strings.Contains(err.Error(), "line 1") {
			t.Fatalf("expected error at line 1, got %v", err)
		}
	}
}

func TestHistoryLineLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	entry := Entry{Time: time.Unix(0, 0).UTC(), ProductID: "item", Currency: "RUB", ProviderID: "shop"}
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	entry.ProviderID += strings.Repeat("x", maxLine-len(raw))
	if err := Append(t.Context(), path, []Entry{entry}); err != nil {
		t.Fatal(err)
	}
	if _, err := Latest(t.Context(), path, nil, nil); err != nil {
		t.Fatal(err)
	}
	entry.ProviderID += "x"
	if err := Append(t.Context(), path, []Entry{entry}); err == nil {
		t.Fatal("oversized entry accepted")
	}
}

func TestAppendCreatesFileOnlyForValidEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	entry := Entry{Time: time.Now(), ProductID: "item", Currency: "RUB", ProviderID: "shop"}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Append(ctx, path, []Entry{entry}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := Append(t.Context(), path, nil); err != nil {
		t.Fatal(err)
	}
	if err := Append(t.Context(), path, []Entry{entry, {}}); err == nil {
		t.Fatal("invalid entry accepted")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected file: %v", err)
	}
	if err := Append(t.Context(), path, []Entry{entry}); err != nil {
		t.Fatal(err)
	}
}
