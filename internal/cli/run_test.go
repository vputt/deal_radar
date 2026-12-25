package cli

import (
	"bytes"
	"context"
	"dealradar/internal/app"
	"dealradar/internal/mockprovider"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func writeConfig(t *testing.T, url string, retry int, adapter string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	data := fmt.Sprintf(`{"timeoutMs":100,"retryCount":%d,"products":[{"id":"headphones-x","title":"Headphones","currency":"RUB"}],"providers":[{"id":"provider-a","adapter":%q,"url":%q}]}`, retry, adapter, url)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPagedReport(t *testing.T) {
	server := httptest.NewServer(mockprovider.NewHandler())
	defer server.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	data := fmt.Sprintf(`{"timeoutMs":2000,"retryCount":0,"products":[{"id":"headphones-x","title":"Headphones","currency":"RUB"}],"providers":[{"id":"provider-d","url":%q}]}`, server.URL+"/provider-d/{productId}")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		var out, diag bytes.Buffer
		code := Run(t.Context(), []string{"--config", path, "--all", "--format", "html"}, &out, &diag)
		if code != 0 || !strings.Contains(out.String(), "Лучшая цена — 689000") ||
			!strings.Contains(out.String(), "699000") || !strings.Contains(out.String(), "попыток 2") ||
			strings.Count(out.String(), "<circle ") != i {
			t.Fatalf("code=%d stderr=%s report=%s", code, &diag, &out)
		}
	}
}

func TestRunSuccess(t *testing.T) {
	server := httptest.NewServer(mockprovider.NewHandler())
	defer server.Close()
	path := writeConfig(t, server.URL+"/provider-a/{productId}", 0, "a")
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), []string{"--config", path, "--product", "headphones-x"}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 || !strings.Contains(stdout.String(), "749000 минимальных единиц RUB") || !strings.Contains(stdout.String(), "provider-a") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunHelpAndInvalidArguments(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want int
	}{
		{args: []string{"--help"}, want: 0},
		{args: nil, want: 2},
		{args: []string{"--unknown"}, want: 2},
		{args: []string{"--config", "x", "--product", "y", "extra"}, want: 2},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(t.Context(), tc.args, &stdout, &stderr); code != tc.want || stdout.Len() != 0 {
			t.Errorf("args=%v code=%d stdout=%q stderr=%q", tc.args, code, stdout.String(), stderr.String())
		}
	}
}

func TestRunRejectsInvalidOptionsBeforeHTTP(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	path := writeConfig(t, server.URL+"/{productId}", 0, "a")
	for _, args := range [][]string{
		{},
		{"--product", "unknown"},
		{"--all", "--product", "headphones-x"},
		{"--all", "--product="},
		{"--all", "--format", "xml"},
		{"--all", "--period", "-1h"},
		{"--all", "--min-interval", "-1s"},
		{"--all", "--webhook-url", "http://example.org/hook"},
		{"--all", "--webhook-url", "http://127.0.0.1:65536/hook"},
		{"--all", "--output", path},
		{"--all", "--output", path + ".out", "--notify-file", path + ".out"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run(t.Context(), append([]string{"--config", path}, args...), &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 || stderr.Len() == 0 || calls.Load() != 0 {
			t.Fatalf("args=%v code=%d stdout=%q stderr=%q calls=%d", args, code, stdout.String(), stderr.String(), calls.Load())
		}
	}
}

func TestRunAllProductsToFile(t *testing.T) {
	server := httptest.NewServer(mockprovider.NewHandler())
	defer server.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	output := filepath.Join(dir, "report.json")
	data := fmt.Sprintf(`{"timeoutMs":1000,"retryCount":0,"products":[
		{"id":"unknown","title":"Missing","currency":"RUB"},
		{"id":"headphones-x","title":"Headphones","currency":"RUB"}],
		"providers":[{"id":"provider-a","url":%q}]}`, server.URL+"/provider-a/{productId}")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--config", path, "--all", "--format", "json", "--output", output}
	var stdout, stderr bytes.Buffer
	if code := Run(t.Context(), args, &stdout, &stderr); code != 0 || stdout.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	body, err := fs.ReadFile(os.DirFS(dir), "report.json")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Status          app.Status
		ProductStatuses map[string]app.Status
	}
	if err := json.Unmarshal(body, &got); err != nil || got.Status != app.StatusPartial ||
		got.ProductStatuses["unknown"] != app.StatusFailed || got.ProductStatuses["headphones-x"] != app.StatusOK {
		t.Fatalf("report=%s err=%v", body, err)
	}
	if code := Run(t.Context(), args, &stdout, &stderr); code != 2 {
		t.Fatalf("existing output: code=%d", code)
	}
	after, readErr := fs.ReadFile(os.DirFS(dir), "report.json")
	if readErr != nil || !bytes.Equal(body, after) {
		t.Fatalf("report changed: %v", readErr)
	}
}

func TestRunAllProviders(t *testing.T) {
	for _, tc := range []struct {
		name      string
		scenarios [3]string
		retry     int
		wantCode  int
		want      string
		wantBest  string
	}{
		{name: "success", want: "Статус: OK", wantBest: `Лучшее предложение: "provider-b"`},
		{name: "partial", scenarios: [3]string{"", "500", ""}, want: "Статус: PARTIAL", wantBest: `Лучшее предложение: "provider-c"`},
		{name: "failed", scenarios: [3]string{"500", "500", "500"}, wantCode: 1, want: "Статус: FAILED", wantBest: "Лучшее предложение: отсутствует"},
		{name: "retry", scenarios: [3]string{"retry", "", ""}, retry: 1, want: "попыток: 2, OK", wantBest: `Лучшее предложение: "provider-b"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(mockprovider.NewHandler())
			defer server.Close()
			path := filepath.Join(t.TempDir(), "config.json")
			data := fmt.Sprintf(`{"timeoutMs":100,"retryCount":%d,"products":[{"id":"headphones-x","title":"Headphones","currency":"RUB"}],"providers":[{"id":"provider-a","adapter":"a","url":%q},{"id":"provider-b","adapter":"b","url":%q},{"id":"provider-c","adapter":"c","url":%q}]}`,
				tc.retry, server.URL+"/provider-a/{productId}?scenario="+tc.scenarios[0], server.URL+"/provider-b/{productId}?scenario="+tc.scenarios[1], server.URL+"/provider-c/{productId}?scenario="+tc.scenarios[2])
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			code := Run(t.Context(), []string{"--config", path, "--product", "headphones-x"}, &stdout, &stderr)
			output := stdout.String()
			if code != tc.wantCode || stderr.Len() != 0 || !strings.Contains(output, tc.want) || !strings.Contains(output, tc.wantBest) {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, output, stderr.String())
			}
			first, second, third := strings.Index(output, `Провайдер: "provider-a"`), strings.Index(output, `Провайдер: "provider-b"`), strings.Index(output, `Провайдер: "provider-c"`)
			if first < 0 || second <= first || third <= second {
				t.Fatalf("provider order: %q", output)
			}
		})
	}
}

func TestRunProviderFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("secret response"))
	}))
	defer server.Close()
	path := writeConfig(t, server.URL+"/{productId}", 0, "a")
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), []string{"--config", path, "--product", "headphones-x"}, &stdout, &stderr)
	if code != 1 || stderr.Len() != 0 || !strings.Contains(stdout.String(), "HTTP 500") || strings.Contains(stdout.String(), "secret response") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunEmptyOffer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("null"))
	}))
	defer server.Close()
	path := writeConfig(t, server.URL+"/{productId}", 0, "a")
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), []string{"--config", path, "--product", "headphones-x"}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 || !strings.Contains(stdout.String(), "Лучшее предложение: отсутствует") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunRejectsLargeConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.json")
	if err := os.WriteFile(path, bytes.Repeat([]byte(" "), maxConfigBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), []string{"--config", path, "--product", "headphones-x"}, &stdout, &stderr)
	if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "exceeds") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

type errorWriter struct{ err error }

func (w errorWriter) Write([]byte) (int, error) { return 0, w.err }

func TestRunOutputErrorAndCancellation(t *testing.T) {
	server := httptest.NewServer(mockprovider.NewHandler())
	defer server.Close()
	path := writeConfig(t, server.URL+"/provider-a/{productId}", 0, "a")
	args := []string{"--config", path, "--product", "headphones-x"}
	var stderr bytes.Buffer
	if code := Run(t.Context(), args, errorWriter{err: errors.New("writer failed")}, &stderr); code != 1 || !strings.Contains(stderr.String(), "writer failed") {
		t.Fatalf("writer: code=%d stderr=%q", code, stderr.String())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var stdout bytes.Buffer
	stderr.Reset()
	if code := Run(ctx, args, &stdout, &stderr); code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "context canceled") {
		t.Fatalf("canceled: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunPriceDrop(t *testing.T) {
	var posts atomic.Int32
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		var alerts []app.Alert
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&alerts) != nil || len(alerts) != 1 || alerts[0].Type != "price_drop" {
			t.Errorf("unexpected webhook: %s %+v", r.Method, alerts)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer hook.Close()
	var price atomic.Int64
	price.Store(100)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"productId":"headphones-x","providerId":"provider-a","title":"Headphones","price":%d,"currency":"RUB","available":true,"deliveryDays":2,"link":"https://example.test/x"}`, price.Load())
	}))
	defer server.Close()
	configPath := writeConfig(t, server.URL+"/{productId}", 0, "a")
	dir := t.TempDir()
	historyPath, notifyPath := filepath.Join(dir, "prices"), filepath.Join(dir, "alerts")
	args := []string{"--config", configPath, "--product", "headphones-x", "--history-file", historyPath, "--notify-file", notifyPath}
	args = append(args, "--period", "24h", "--format", "json", "--webhook-url", hook.URL)
	var output, diagnostic bytes.Buffer
	run := func() int { output.Reset(); diagnostic.Reset(); return Run(t.Context(), args, &output, &diagnostic) }
	if code := run(); code != 0 {
		t.Fatalf("first: %d %s", code, &diagnostic)
	}
	if _, err := os.Stat(notifyPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected notification file: %v", err)
	}
	if err := os.WriteFile(notifyPath, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	price.Store(90)
	if code := run(); code != 0 || !strings.Contains(output.String(), "price_drop") {
		t.Fatalf("second: %d %s %s", code, &output, &diagnostic)
	}
	if posts.Load() != 1 || !strings.Contains(output.String(), `"changeMinor":-10`) {
		t.Fatalf("posts=%d report=%s", posts.Load(), &output)
	}
	contents, err := fs.ReadFile(os.DirFS(dir), "alerts")
	if err != nil {
		t.Fatal(err)
	}
	line, ok := strings.CutPrefix(string(contents), "{}\n")
	var alert app.Alert
	if !ok || json.Unmarshal([]byte(line), &alert) != nil || alert != (app.Alert{Type: "price_drop", ProductID: "headphones-x", ProviderID: "provider-a", Currency: "RUB", AmountMinor: 90}) {
		t.Fatalf("notifications: %q", contents)
	}
	if writeErr := os.WriteFile(historyPath, []byte("{"), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	if code := run(); code != 1 || diagnostic.Len() == 0 {
		t.Fatalf("broken history: %d %s", code, &diagnostic)
	}
	after, err := fs.ReadFile(os.DirFS(dir), "alerts")
	if err != nil || !bytes.Equal(contents, after) {
		t.Fatalf("notifications after failure: %q %v", after, err)
	}
}
