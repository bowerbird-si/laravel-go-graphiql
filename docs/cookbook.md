# Cookbook

Complete recipes for authenticated GraphiQL routes, multiple endpoints and domains, strict Content Security Policy nonces, and standalone `net/http` handlers.

## 1. Protected GraphiQL route with session CSRF and auth middleware

**Goal:** Enable GraphiQL outside local development behind Laravel for Go session authentication, an explicit admin authorization policy, and session-based CSRF protection on GraphQL requests.

**Setup:** Reuse your application's existing `models.User` type (whose `AuthPassword()` returns its stored password hash) and its configured `auth.Session[models.User]{}` guard and user provider, then register `laravelgraphiql.New(...)` with `RouteGroupWeb`, `CSRF: true`, `auth.Authenticate{}`, and an authorization middleware that checks the authenticated user's role.

```go
package app

import (
	"context"
	"net/http"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/web"

	"example.com/myapp/models"
	"github.com/bowerbird-si/laravel-go-graphiql/laravelgraphiql"
)

func accessGraphiQL(_ context.Context, user *models.User) error {
	return auth.Allow(user != nil && user.IsAdmin)
}

func requireAdmin(r *web.Request, next web.Next) *web.Response {
	allowed, err := auth.Can[models.User](r, accessGraphiQL)
	if err != nil {
		return web.Fail(err)
	}
	if !allowed {
		return web.Abort(http.StatusForbidden)
	}
	return next(r)
}

func Options(users auth.Users[models.User]) laravel.Options {
	return laravel.Options{
		// Keep your application's configured user provider and password-backed
		// auth.Session[models.User] guard so login sessions stay bound to the
		// user's password fingerprint.
		Users: []laravel.UserProvider{laravel.Users[models.User](users)},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
		},
		Packages: []laravel.Package{
			laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
				cfg.Routes = []laravelgraphiql.RouteConfig{
					{
						URI:      "/graphiql",
						Prefix:   "admin",
						Name:     "graphiql.admin",
						Endpoint: "/admin/graphql",
						Title:    "Admin GraphiQL",
						Group:    laravelgraphiql.RouteGroupWeb,
						Middleware: []web.Middleware{
							auth.Authenticate{},
							web.MiddlewareFunc(requireAdmin),
						},
						CSRF: true,
					},
				}
			}),
		},
	}
}
```

**How it works and pitfalls:**
- `Prefix: "admin"` and `URI: "/graphiql"` mount the route at `GET /admin/graphiql` under route name `graphiql.admin`.
- Reuse your application's existing `auth.Authenticatable` user model (backed by real password hashes) and `auth.Session[models.User]{}` guard rather than introducing a separate unbacked user type.
- `auth.Authenticate{}` rejects unauthenticated visitors before the authorization policy runs, and `requireAdmin` evaluates `accessGraphiQL` against the session-authenticated user.
- `RouteGroupWeb` installs Laravel's session middleware so `r.Session().Token()` is populated. Setting `CSRF: true` on a `RouteGroupBare` route without session middleware returns HTTP `500` rather than omitting CSRF protection.
- `laravelgraphiql` emits `Cache-Control: private, no-store` on every GraphiQL IDE response.
- Set `GRAPHIQL_ENABLED=true` only in environments where the route should be active.

## 2. Multiple routes across schemas and domains

**Goal:** Serve separate GraphiQL UIs for public and internal GraphQL schemas, including a dedicated subdomain and named route lookups.

**Setup:** Configure multiple `RouteConfig` entries with distinct paths or domains and unique non-empty names.

```go
package app

import (
	laravel "go.laravel.com"

	"github.com/bowerbird-si/laravel-go-graphiql/laravelgraphiql"
)

func MultiSchemaPackage() laravel.Package {
	return laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
		cfg.Routes = []laravelgraphiql.RouteConfig{
			{
				URI:      "/graphiql",
				Name:     "graphiql.v1",
				Endpoint: "/graphql",
				Title:    "GraphQL v1",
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
	})
}
```

**How it works and pitfalls:**
- Each route binds its own `RouteConfig` directly to its handler.
- Use `urls.Route(ctx, "graphiql.v1")` or `urls.Route(ctx, "graphiql.v2")` to build URLs to each route.
- Duplicate route names or colliding `(Group, Domain, NormalizedPath)` entries fail application startup with `laravelgraphiql.ErrInvalidConfig`.

## 3. Strict Content Security Policy with per-request nonces

**Goal:** Serve GraphiQL under a strict nonce-based CSP header without `'unsafe-inline'`.

**Setup:** Attach middleware that generates a cryptographic base64 nonce per request, attaches it with `vite.WithCSPNonce`, and sends the matching `Content-Security-Policy` header.

```go
package app

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"

	"go.laravel.com/vite"
	"go.laravel.com/web"
)

func GraphiQLCSPMiddleware() web.Middleware {
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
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
}
```

**How it works and pitfalls:**
- `laravelgraphiql` reads `vite.CSPNonce(r)` automatically and emits `nonce="..."` on the inline `<style>`, both `<link rel="stylesheet">` tags, all four external `<script>` tags, and the inline bootstrap `<script>`.
- If you run `graphiql:download-assets` and serve assets locally, you can tighten `script-src`, `style-src`, and `img-src` to `'self'` plus `'nonce-...'`.

## 4. Standalone `net/http` handler without Laravel

**Goal:** Serve GraphiQL from a plain Go HTTP server importing only the stdlib-only root `graphiql` package.

**Setup:** Generate a per-request nonce and call `graphiql.WritePage` directly inside an `http.HandlerFunc`.

```go
package standalone

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"

	"github.com/bowerbird-si/laravel-go-graphiql"
)

func Handler(endpoint, subscription string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var raw [18]byte
		if _, err := rand.Read(raw[:]); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		nonce := base64.StdEncoding.EncodeToString(raw[:])

		opts, err := graphiql.NewPageOptions(
			graphiql.WithEndpoint(endpoint),
			graphiql.WithSubscriptionEndpoint(subscription),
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
}
```

**How it works and pitfalls:**
- The root `graphiql` package has zero external dependencies and compiles cleanly on `GOARCH=386`.
- `NewPageOptions` validates endpoints, subscription URLs, language tags, headers, and nonces before writing any response bytes.
