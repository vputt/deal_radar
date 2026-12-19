package cli

import (
	"bytes"
	"context"
	"dealradar/internal/mockprovider"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestBuiltCLI(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	binaryName := "deal-radar"
	if runtime.GOOS == "windows" {
		binaryName += ".exe"
	}
	binaryPath := filepath.Join(t.TempDir(), binaryName)
	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-o", binaryPath, "./cmd/deal-radar") //nolint:gosec // Путь к бинарнику создан тестом во временном каталоге
	build.Dir = filepath.Join("..", "..")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}

	server := httptest.NewServer(mockprovider.NewHandler())
	defer server.Close()
	configPath := filepath.Join(t.TempDir(), "config.json")
	configData := fmt.Sprintf(`{"timeoutMs":1000,"retryCount":0,"products":[{"id":"headphones-x","title":"Wireless Headphones X","currency":"RUB"},{"id":"missing","title":"Missing","currency":"RUB"}],"providers":[{"id":"provider-a","url":%q}]}`, server.URL+"/provider-a/{productId}")
	if err := os.WriteFile(configPath, []byte(configData), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		args     []string
		wantCode int
		wantText string
	}{
		{name: "success", args: []string{"--config", configPath, "--product", "headphones-x"}, wantCode: 0, wantText: "749000 минимальных единиц RUB"},
		{name: "all products", args: []string{"--config", configPath, "--all", "--format", "json"}, wantText: `"status":"PARTIAL"`},
		{name: "provider failure", args: []string{"--config", configPath, "--product", "missing"}, wantCode: 1, wantText: "FAILED"},
		{name: "invalid arguments", wantCode: 2, wantText: "--config"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.CommandContext(ctx, binaryPath, tc.args...) //nolint:gosec // Тест запускает собранный им бинарник с заданными аргументами
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			code := 0
			if err != nil {
				var exitErr *exec.ExitError
				if !errors.As(err, &exitErr) {
					t.Fatalf("run CLI: %v", err)
				}
				code = exitErr.ExitCode()
			}
			if code != tc.wantCode {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			output := stdout.String() + stderr.String()
			if !strings.Contains(output, tc.wantText) {
				t.Fatalf("missing %q in stdout=%q stderr=%q", tc.wantText, stdout.String(), stderr.String())
			}
			if tc.wantCode == 0 && stderr.Len() != 0 {
				t.Fatalf("stdout=%q stderr=%q", stdout.String(), stderr.String())
			}
		})
	}
}
