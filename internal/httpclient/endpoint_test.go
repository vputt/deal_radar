package httpclient

import (
	"net/url"
	"strings"
	"testing"
)

func TestParseEndpoint(t *testing.T) {
	valid := []string{
		"http://localhost:8000/a/{productId}",
		"http://[::1]:65535/a/{productId}",
		"https://example.com/a/{productId}?scenario=ok",
	}

	for _, raw := range valid {
		if _, err := ParseEndpoint(raw); err != nil {
			t.Errorf("ParseEndpoint(%q): %v", raw, err)
		}
	}

	invalid := []string{
		"",
		"ftp://example.com/{productId}",
		"https://:8000/{productId}",
		"http://localhost:65536/{productId}",
		"http://localhost:0/{productId}",
		"http://localhost:/{productId}",
		"https://example.com/a",
		"https://example.com/{productId}/{productId}",
		"https://example.com/item-{productId}",
		"https://example.com/a?id={productId}",
		"https://user:pass@example.com/{productId}",
		"https://example.com/{productId}#section",
		"https://example.com/%zz/{productId}",
	}

	for _, raw := range invalid {
		if _, err := ParseEndpoint(raw); err == nil {
			t.Errorf("expected error for %q", raw)
		}
	}
}

func TestEndpointURL(t *testing.T) {
	endpoint, err := ParseEndpoint(
		"https://example.com/a%2Fb/é/{productId}?scenario=ok",
	)
	if err != nil {
		t.Fatal(err)
	}

	ids := []string{
		"headphones-x",
		"product 1",
		"a/b",
		"a?b",
		"a#b",
		"a%b",
		"a%2Fb",
		"товар",
	}

	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			got, err := endpoint.URL(id)
			if err != nil {
				t.Fatal(err)
			}

			u, err := url.Parse(got)
			if err != nil {
				t.Fatal(err)
			}

			parts := strings.Split(u.EscapedPath(), "/")

			if u.Scheme != "https" ||
				u.Host != "example.com" ||
				u.RawQuery != "scenario=ok" ||
				len(parts) != 4 ||
				parts[1] != "a%2Fb" ||
				parts[2] != "%C3%A9" {
				t.Fatalf("unexpected URL: %s", got)
			}

			decoded, err := url.PathUnescape(parts[3])
			if err != nil || decoded != id {
				t.Errorf(
					"decoded ID = %q, err = %v, want %q",
					decoded, err, id,
				)
			}
		})
	}
}

func TestEndpointInvalidID(t *testing.T) {
	endpoint, err := ParseEndpoint(
		"http://localhost:8000/a/{productId}",
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"", " ", " id", "id ", ".", ".."} {
		if _, err := endpoint.URL(id); err == nil {
			t.Errorf("expected error for ID %q", id)
		}
	}

	if _, err := (Endpoint{}).URL("id"); err == nil {
		t.Error("expected error for zero endpoint")
	}
}
