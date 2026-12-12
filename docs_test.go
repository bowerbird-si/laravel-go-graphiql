package graphiql_test

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-graphiql"
)

// TestStandaloneCookbookHandler verifies the standalone net/http recipe from
// docs/cookbook.md and docs/home.toml.
func TestStandaloneCookbookHandler(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var raw [18]byte
		if _, err := rand.Read(raw[:]); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		nonce := base64.StdEncoding.EncodeToString(raw[:])

		opts, err := graphiql.NewPageOptions(
			graphiql.WithEndpoint("/graphql"),
			graphiql.WithSubscriptionEndpoint("wss://api.example.com/graphql"),
			graphiql.WithTitle("API Explorer"),
			graphiql.WithCSPNonce(nonce),
		)
		if err != nil {
			http.Error(w, "invalid GraphiQL options", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "script-src 'nonce-"+nonce+"' https://cdn.jsdelivr.net; style-src 'nonce-"+nonce+"' https://cdn.jsdelivr.net")
		_ = graphiql.WritePage(w, opts)
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/graphiql", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("Content-Type = %q", ct)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "'nonce-") {
		t.Errorf("missing CSP nonce header: %q", csp)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>API Explorer</title>") {
		t.Errorf("missing rendered title")
	}
	if !strings.Contains(body, `integrity="sha384-`) {
		t.Errorf("missing SRI integrity attributes")
	}
}
