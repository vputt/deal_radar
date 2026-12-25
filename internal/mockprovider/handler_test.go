package mockprovider

import (
	"context"
	"dealradar/internal/provider"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func mockResponse(t *testing.T, client *http.Client, method, address string) (int, []byte, string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request) //nolint:bodyclose // Тело закрывается ниже в этой функции
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, body, response.Header.Get("Content-Type")
}

func TestNewHandlerSuccess(t *testing.T) {
	server := httptest.NewServer(NewHandler())
	defer server.Close()
	for _, tc := range []struct {
		id      string
		decode  provider.Decoder
		wantSum int64
	}{
		{id: "provider-a", decode: provider.DecodeA, wantSum: 749000},
		{id: "provider-b", decode: provider.DecodeB, wantSum: 699000},
		{id: "provider-c", decode: provider.DecodeC, wantSum: 729000},
	} {
		t.Run(tc.id, func(t *testing.T) {
			status, body, contentType := mockResponse(t, server.Client(), http.MethodGet, server.URL+"/"+tc.id+"/headphones-x")
			if status != http.StatusOK || contentType != "application/json" {
				t.Fatalf("status=%d contentType=%q body=%q", status, contentType, body)
			}
			offers, err := tc.decode(body, "headphones-x", tc.id)
			if err != nil || len(offers) != 1 || offers[0].Price.AmountMinor != tc.wantSum {
				t.Fatalf("offers=%+v err=%v", offers, err)
			}
		})
	}
}

func TestNewHandlerScenarios(t *testing.T) {
	server := httptest.NewServer(NewHandler())
	defer server.Close()
	for _, providerID := range []string{"provider-a", "provider-b", "provider-c"} {
		for _, tc := range []struct {
			scenario string
			status   int
		}{
			{scenario: "empty", status: http.StatusOK},
			{scenario: "invalid", status: http.StatusOK},
			{scenario: "429", status: http.StatusTooManyRequests},
			{scenario: "500", status: http.StatusInternalServerError},
			{scenario: "unknown", status: http.StatusBadRequest},
		} {
			t.Run(providerID+"/"+tc.scenario, func(t *testing.T) {
				status, body, _ := mockResponse(t, server.Client(), http.MethodGet, server.URL+"/"+providerID+"/headphones-x?scenario="+tc.scenario)
				if status != tc.status {
					t.Fatalf("status=%d body=%q", status, body)
				}
				if tc.scenario == "invalid" && string(body) != "{" {
					t.Fatalf("expected invalid JSON, got %q", body)
				}
				if tc.scenario == "empty" {
					var decoder provider.Decoder
					switch providerID {
					case "provider-a":
						decoder = provider.DecodeA
					case "provider-b":
						decoder = provider.DecodeB
					case "provider-c":
						decoder = provider.DecodeC
					}
					offers, err := decoder(body, "headphones-x", providerID)
					if err != nil || len(offers) != 0 {
						t.Fatalf("empty response: offers=%+v err=%v", offers, err)
					}
				}
			})
		}
	}
}

func TestRetryTrackerEvictsOldest(t *testing.T) {
	first := newRetryTracker(2)
	a, b, c := retryKey{caseID: "a"}, retryKey{caseID: "b"}, retryKey{caseID: "c"}
	first(a)
	first(b)
	first(c)
	if first(b) || !first(a) {
		t.Fatal("expected the oldest retry case to be evicted")
	}
}

func TestNewHandlerRetry(t *testing.T) {
	server := httptest.NewServer(NewHandler())
	defer server.Close()
	for _, tc := range []struct {
		provider string
		caseID   string
		want     int
	}{
		{"provider-a", "first", http.StatusInternalServerError},
		{"provider-a", "first", http.StatusOK},
		{"provider-a", "first", http.StatusOK},
		{"provider-a", "second", http.StatusInternalServerError},
		{"provider-b", "first", http.StatusInternalServerError},
		{"provider-b", "first", http.StatusOK},
	} {
		address := server.URL + "/" + tc.provider + "/headphones-x?scenario=retry&caseId=" + tc.caseID
		status, _, _ := mockResponse(t, server.Client(), http.MethodGet, address)
		if status != tc.want {
			t.Fatalf("%s/%s: status=%d want=%d", tc.provider, tc.caseID, status, tc.want)
		}
	}
	other := httptest.NewServer(NewHandler())
	defer other.Close()
	status, _, _ := mockResponse(t, other.Client(), http.MethodGet, other.URL+"/provider-a/headphones-x?scenario=retry&caseId=first")
	if status != http.StatusInternalServerError {
		t.Fatalf("retry state leaked between handlers: %d", status)
	}
	status, _, _ = mockResponse(t, server.Client(), http.MethodGet, server.URL+"/provider-a/headphones-x?scenario=retry&caseId="+strings.Repeat("x", 65))
	if status != http.StatusBadRequest {
		t.Fatalf("accepted long caseId: %d", status)
	}
}

func TestNewHandlerNotFoundAndMethod(t *testing.T) {
	server := httptest.NewServer(NewHandler())
	defer server.Close()
	for _, path := range []string{"/provider-a/unknown", "/provider-b/unknown", "/provider-c/unknown", "/provider-e/headphones-x", "/provider-d/headphones-x?page=3", "/provider-a/a%2Fb"} {
		status, _, _ := mockResponse(t, server.Client(), http.MethodGet, server.URL+path)
		if status != http.StatusNotFound {
			t.Errorf("%s: status=%d", path, status)
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodHead} {
		status, _, _ := mockResponse(t, server.Client(), method, server.URL+"/provider-a/headphones-x")
		if status != http.StatusMethodNotAllowed {
			t.Errorf("%s: status=%d", method, status)
		}
	}
}

func TestNewHandlerSlowCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	request := httptest.NewRequestWithContext(ctx, http.MethodGet, "/provider-c/headphones-x?scenario=slow", nil)
	response := httptest.NewRecorder()
	NewHandler().ServeHTTP(response, request)
	if response.Body.Len() != 0 {
		t.Fatalf("canceled request received body: %q", response.Body.String())
	}
}
