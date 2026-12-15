package laravelgraphiql_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/vite"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-graphiql/laravelgraphiql"
)

type cookbookUser struct {
	ID            string
	Email         string
	PasswordHash  string
	RememberToken string
	IsAdmin       bool
}

func (u cookbookUser) AuthIdentifier() string    { return u.ID }
func (u cookbookUser) AuthPassword() string      { return u.PasswordHash }
func (u cookbookUser) AuthRememberToken() string { return u.RememberToken }

type cookbookUsers struct {
	byID map[string]*cookbookUser
}

func (u cookbookUsers) Find(_ context.Context, id string) (*cookbookUser, error) {
	return u.byID[id], nil
}

func (u cookbookUsers) FindForLogin(_ context.Context, login string) (*cookbookUser, error) {
	for _, user := range u.byID {
		if user.Email == login {
			return user, nil
		}
	}
	return nil, nil
}

func (u cookbookUsers) FindByEmail(ctx context.Context, email string) (*cookbookUser, error) {
	return u.FindForLogin(ctx, email)
}

func (u cookbookUsers) UpdatePassword(_ context.Context, user *cookbookUser, hash string) error {
	user.PasswordHash = hash
	return nil
}

func (u cookbookUsers) UpdateRememberToken(_ context.Context, user *cookbookUser, token string) error {
	user.RememberToken = token
	return nil
}

func cookbookAccessGraphiQL(_ context.Context, user *cookbookUser) error {
	return auth.Allow(user != nil && user.IsAdmin)
}

// TestCookbookRecipes verifies the Laravel for Go recipes from docs/cookbook.md,
// including a full login and session-cookie round-trip through auth.Session.
func TestCookbookRecipes(t *testing.T) {
	t.Parallel()

	adminUser := &cookbookUser{
		ID:           "1",
		Email:        "admin@example.com",
		PasswordHash: "$2a$10$exampleAdminPasswordHashValueForSessionBinding",
		IsAdmin:      true,
	}
	regularUser := &cookbookUser{
		ID:           "2",
		Email:        "member@example.com",
		PasswordHash: "$2a$10$exampleMemberPasswordHashValueForSessionBinding",
		IsAdmin:      false,
	}
	store := cookbookUsers{
		byID: map[string]*cookbookUser{
			adminUser.ID:   adminUser,
			regularUser.ID: regularUser,
		},
	}

	requireAdmin := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		allowed, err := auth.Can[cookbookUser](r, cookbookAccessGraphiQL)
		if err != nil {
			return web.Fail(err)
		}
		if !allowed {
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
		Users: []laravel.UserProvider{laravel.Users[cookbookUser](store)},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[cookbookUser]{})
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/test-login/{id}", func(req *web.Request) *web.Response {
					user := store.byID[req.PathValue("id")]
					if user == nil {
						return web.Abort(http.StatusNotFound)
					}
					if err := auth.Login(req, user, false); err != nil {
						return web.Fail(err)
					}
					return web.Text("signed-in")
				})
			},
		},
		Packages: []laravel.Package{
			laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
				cfg.Enabled = new(true)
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
							requireAdmin,
							cspMW,
						},
						CSRF: true,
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

	// Recipe 1 + 3: Guest receives 401.
	client.Get("/admin/graphiql").AssertStatus(http.StatusUnauthorized)

	// Full login -> session cookie round-trip as non-admin receives 403.
	memberBrowser := client.NewBrowser()
	memberBrowser.Get("/test-login/2").AssertOK()
	memberBrowser.Get("/admin/graphiql").AssertStatus(http.StatusForbidden)

	// Full login -> session cookie round-trip as admin receives 200 with CSP, CSRF, and no-store cache control.
	adminBrowser := client.NewBrowser()
	adminBrowser.Get("/test-login/1").AssertOK()
	adminResp := adminBrowser.Get("/admin/graphiql").AssertOK()
	if !strings.Contains(adminResp.Header.Get("Content-Security-Policy"), "'nonce-") {
		t.Errorf("missing CSP header: %q", adminResp.Header.Get("Content-Security-Policy"))
	}
	if cc := adminResp.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", cc)
	}
	if !strings.Contains(adminResp.Body, "<title>Admin GraphiQL</title>") {
		t.Errorf("missing Admin GraphiQL title")
	}
	if !strings.Contains(adminResp.Body, `<meta name="csrf-token"`) {
		t.Errorf("missing csrf-token meta tag")
	}

	// Recipe 2: Subdomain route with static header also emits Cache-Control: private, no-store.
	v2Resp := client.Get("http://graphql.example.com/v2/graphiql").AssertOK()
	if !strings.Contains(v2Resp.Body, `"X-Schema-Version": "2"`) {
		t.Errorf("missing static schema version header")
	}
	if cc := v2Resp.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("v2 Cache-Control = %q, want private, no-store", cc)
	}
}
