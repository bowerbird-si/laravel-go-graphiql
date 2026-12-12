package laravelgraphiql_test

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/vite"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-graphiql/laravelgraphiql"
)

// TestCookbookRecipes verifies the Laravel for Go recipes from docs/cookbook.md.
func TestCookbookRecipes(t *testing.T) {
	t.Parallel()

	requireAdmin := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		if r.Header.Get("X-Admin-Verified") != "1" {
			return web.Abort(http.StatusForbidden)
		}
		return next(r)
	})

	cspMW := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		var raw [18]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return web.Fail(err)
		}
		nonce := base64.StdEncoding.EncodeToString(raw[:])
		res := next(r.WithContext(vite.WithCSPNonce(r.Context(), nonce)))
		policy := fmt.Sprintf(
			"default-src 'self'; script-src 'nonce-%s' https://cdn.jsdelivr.net; style-src 'nonce-%s' https://cdn.jsdelivr.net; img-src 'self' https://raw.githubusercontent.com; connect-src 'self' wss:",
			nonce, nonce,
		)
		return res.WithHeader("Content-Security-Policy", policy)
	})

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
				cfg.Enabled = new(true)
				cfg.Routes = []laravelgraphiql.RouteConfig{
					{
						URI:        "/graphiql",
						Prefix:     "admin",
						Name:       "graphiql.admin",
						Endpoint:   "/admin/graphql",
						Title:      "Admin GraphiQL",
						Group:      laravelgraphiql.RouteGroupWeb,
						Middleware: []web.Middleware{requireAdmin, cspMW},
						CSRF:       true,
					},
					{
						URI:                  "/v2/graphiql",
						Name:                 "graphiql.v2",
						Domain:               "graphql.example.com",
						Endpoint:             "https://graphql.example.com/v2/graphql",
						SubscriptionEndpoint: "wss://graphql.example.com/v2/graphql",
						Title:                "GraphQL v2",
						Headers:              map[string]string{"X-Schema-Version": "2"},
					},
				}
			}),
		},
	})

	// Recipe 1 + 3: Unauthenticated request is rejected; authenticated request receives CSP + CSRF.
	client.Get("/admin/graphiql").AssertStatus(http.StatusForbidden)
	adminResp := client.WithHeader("X-Admin-Verified", "1").Get("/admin/graphiql").AssertOK()
	if !strings.Contains(adminResp.Header.Get("Content-Security-Policy"), "'nonce-") {
		t.Errorf("missing CSP header: %q", adminResp.Header.Get("Content-Security-Policy"))
	}
	if !strings.Contains(adminResp.Body, "<title>Admin GraphiQL</title>") {
		t.Errorf("missing Admin GraphiQL title")
	}
	if !strings.Contains(adminResp.Body, `<meta name="csrf-token"`) {
		t.Errorf("missing csrf-token meta tag")
	}

	// Recipe 2: Subdomain route with static header.
	v2Resp := client.Get("http://graphql.example.com/v2/graphiql").AssertOK()
	if !strings.Contains(v2Resp.Body, `"X-Schema-Version": "2"`) {
		t.Errorf("missing static schema version header")
	}
}
