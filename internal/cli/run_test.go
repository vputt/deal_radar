package cli

import (
	"bytes"
	"context"
	"dealradar/internal/mockprovider"
	"errors"
	"fmt"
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

func TestRunRejectsUnknownProductBeforeHTTP(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	path := writeConfig(t, server.URL+"/{productId}", 0, "a")
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), []string{"--config", path, "--product", "unknown"}, &stdout, &stderr)
	if code != 2 || stdout.Len() != 0 || stderr.Len() == 0 || calls.Load() != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q calls=%d", code, stdout.String(), stderr.String(), calls.Load())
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
