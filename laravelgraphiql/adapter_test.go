package laravelgraphiql_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"golang.org/x/net/html"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/urls"
	"go.laravel.com/vite"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-graphiql"
	"github.com/bowerbird-si/laravel-go-graphiql/laravelgraphiql"
)

func loadAdapterFixtureCase(t *testing.T, fileName, caseID string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "testdata", "conformance", fileName))
	if err != nil {
		t.Fatalf("read fixture %s: %v", fileName, err)
	}
	var envelope struct {
		Cases []json.RawMessage `json:"cases"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("unmarshal %s: %v", fileName, err)
	}
	for _, entry := range envelope.Cases {
		var meta struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(entry, &meta); err != nil {
			t.Fatalf("unmarshal case id in %s: %v", fileName, err)
		}
		if meta.ID == caseID {
			return entry
		}
	}
	t.Fatalf("fixture %s missing case %q", fileName, caseID)
	return nil
}

func TestEmbeddedViewMatchesCoreDefaultTemplate(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("views", "index.html"))
	if err != nil {
		t.Fatalf("read views/index.html: %v", err)
	}
	if string(raw) != graphiql.DefaultTemplate {
		t.Fatalf("embedded views/index.html drifted from graphiql.DefaultTemplate")
	}
}

func TestConfigEnabledDefaultsLocalOnlyAndObeysOverrides(t *testing.T) {
	t.Parallel()

	// config:enabled-unset-in-production (diverged: disabled outside local when unset)
	var prodCase struct {
		ID     string `json:"id"`
		AppEnv string `json:"app_env"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "config.json", "config:enabled-unset-in-production"), &prodCase); err != nil {
		t.Fatalf("decode config:enabled-unset-in-production: %v", err)
	}

	cfg := laravelgraphiql.DefaultConfig()
	if !cfg.IsEnabled(config.Local) {
		t.Errorf("[%s] default config should be enabled in local", prodCase.ID)
	}
	for _, env := range []config.Environment{config.Environment(prodCase.AppEnv), config.Staging, config.Testing, config.Environment("custom")} {
		if cfg.IsEnabled(env) {
			t.Errorf("[%s] default config should be disabled in %q when GRAPHIQL_ENABLED is unset", prodCase.ID, env)
		}
	}

	// Verify HTTP route registration in production (unset => 404).
	prodClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New()},
	}, laraveltest.Env(map[string]string{
		"APP_ENV": prodCase.AppEnv,
		"APP_URL": "http://example.com",
	}))
	prodClient.Get("/graphiql").AssertStatus(http.StatusNotFound)

	// Verify HTTP route registration in local (unset => 200).
	localClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New()},
	}, laraveltest.Env(map[string]string{
		"APP_ENV": "local",
	}))
	localClient.Get("/graphiql").AssertOK()

	// config:enabled-env-true (explicit opt-in in production => 200)
	var trueCase struct {
		ID  string            `json:"id"`
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "config.json", "config:enabled-env-true"), &trueCase); err != nil {
		t.Fatalf("decode config:enabled-env-true: %v", err)
	}
	envTrue := map[string]string{
		"APP_ENV": "production",
		"APP_URL": "http://example.com",
	}
	for k, v := range trueCase.Env {
		envTrue[k] = v
	}
	enabledClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New()},
	}, laraveltest.Env(envTrue))
	enabledClient.Get("/graphiql").AssertOK()

	// config:enabled-env-false (explicit opt-out in local => 404)
	var falseCase struct {
		ID  string            `json:"id"`
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "config.json", "config:enabled-env-false"), &falseCase); err != nil {
		t.Fatalf("decode config:enabled-env-false: %v", err)
	}
	envFalse := map[string]string{"APP_ENV": "local"}
	for k, v := range falseCase.Env {
		envFalse[k] = v
	}
	disabledClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New()},
	}, laraveltest.Env(envFalse))
	disabledClient.Get("/graphiql").AssertStatus(http.StatusNotFound)
}

func TestConfigDefaultsAndSubscriptionEnvMatchFixtures(t *testing.T) {
	t.Parallel()

	// config:defaults
	var defaultsCase struct {
		ID     string `json:"id"`
		Config struct {
			Routes map[string]struct {
				Name                 string  `json:"name"`
				Endpoint             string  `json:"endpoint"`
				SubscriptionEndpoint *string `json:"subscription-endpoint"`
			} `json:"routes"`
		} `json:"config"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "config.json", "config:defaults"), &defaultsCase); err != nil {
		t.Fatalf("decode config:defaults: %v", err)
	}

	def := laravelgraphiql.DefaultConfig()
	if len(def.Routes) != 1 {
		t.Fatalf("[%s] len(DefaultConfig().Routes) = %d, want 1", defaultsCase.ID, len(def.Routes))
	}
	wantRoute := defaultsCase.Config.Routes["/graphiql"]
	gotRoute := def.Routes[0]
	if gotRoute.URI != "/graphiql" || gotRoute.Name != wantRoute.Name || gotRoute.Endpoint != wantRoute.Endpoint {
		t.Errorf("[%s] default route = %+v, want uri=/graphiql name=%q endpoint=%q", defaultsCase.ID, gotRoute, wantRoute.Name, wantRoute.Endpoint)
	}
	if wantRoute.SubscriptionEndpoint == nil && gotRoute.SubscriptionEndpoint != "" {
		t.Errorf("[%s] default subscription endpoint = %q, want empty", defaultsCase.ID, gotRoute.SubscriptionEndpoint)
	}

	// config:subscription-endpoint-env
	var subCase struct {
		ID                   string            `json:"id"`
		Env                  map[string]string `json:"env"`
		SubscriptionEndpoint string            `json:"subscription_endpoint"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "config.json", "config:subscription-endpoint-env"), &subCase); err != nil {
		t.Fatalf("decode config:subscription-endpoint-env: %v", err)
	}
	envMap := map[string]string{"APP_ENV": "local"}
	for k, v := range subCase.Env {
		envMap[k] = v
	}
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New()},
	}, laraveltest.Env(envMap))

	resp := client.Get("/graphiql").AssertOK()
	wantSubJSON, _ := json.Marshal(subCase.SubscriptionEndpoint)
	if !strings.Contains(resp.Body, "subscriptionUrl: "+string(wantSubJSON)+",") {
		t.Errorf("[%s] response missing subscriptionUrl %s", subCase.ID, string(wantSubJSON))
	}
}

func TestRoutesRegistrationMultipleNamedAndDisabled(t *testing.T) {
	t.Parallel()

	// route:default-registered
	var defaultReg struct {
		ID                string `json:"id"`
		ResponseStatus    int    `json:"response_status"`
		ContentTypeIsHTML bool   `json:"content_type_is_html"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "routes.json", "route:default-registered"), &defaultReg); err != nil {
		t.Fatalf("decode route:default-registered: %v", err)
	}
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New()},
	}, laraveltest.Env(map[string]string{"APP_ENV": "local"}))
	res := client.Get("/graphiql").AssertStatus(defaultReg.ResponseStatus)
	if defaultReg.ContentTypeIsHTML && !strings.Contains(res.Header.Get("Content-Type"), "text/html") {
		t.Errorf("[%s] Content-Type = %q, want text/html", defaultReg.ID, res.Header.Get("Content-Type"))
	}

	// route:disabled-not-registered
	var disabledCase struct {
		ID             string `json:"id"`
		ResponseStatus int    `json:"response_status"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "routes.json", "route:disabled-not-registered"), &disabledCase); err != nil {
		t.Fatalf("decode route:disabled-not-registered: %v", err)
	}
	disabledClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Enabled = new(false)
		})},
	}, laraveltest.Env(map[string]string{"APP_ENV": "local"}))
	disabledClient.Get("/graphiql").AssertStatus(disabledCase.ResponseStatus)

	// config:multiple-routes
	var configMulti struct {
		ID             string   `json:"id"`
		RegisteredURIs []string `json:"registered_uris"`
		Routes         map[string]struct {
			Name                 string   `json:"name"`
			Endpoint             string   `json:"endpoint"`
			SubscriptionEndpoint *string  `json:"subscription-endpoint"`
			Middleware           []string `json:"middleware"`
		} `json:"routes"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "config.json", "config:multiple-routes"), &configMulti); err != nil {
		t.Fatalf("decode config:multiple-routes: %v", err)
	}
	var cfgMultiRoutes []laravelgraphiql.RouteConfig
	for uri, entry := range configMulti.Routes {
		rc := laravelgraphiql.RouteConfig{
			URI:      uri,
			Name:     entry.Name,
			Endpoint: entry.Endpoint,
		}
		if entry.SubscriptionEndpoint != nil {
			rc.SubscriptionEndpoint = *entry.SubscriptionEndpoint
		}
		if slices.Contains(entry.Middleware, "web") {
			rc.Group = laravelgraphiql.RouteGroupWeb
		}
		cfgMultiRoutes = append(cfgMultiRoutes, rc)
	}
	cfgMultiClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Enabled = new(true)
			cfg.Routes = cfgMultiRoutes
		})},
	})
	for _, uri := range configMulti.RegisteredURIs {
		cfgMultiClient.Get("/" + uri).AssertOK()
	}

	// route:multiple-routes
	var multiCase struct {
		ID                       string `json:"id"`
		V1Status                 int    `json:"v1_status"`
		V1FetcherURL             string `json:"v1_fetcher_url"`
		V2Status                 int    `json:"v2_status"`
		V2FetcherURL             string `json:"v2_fetcher_url"`
		V2FetcherSubscriptionURL string `json:"v2_fetcher_subscription_url"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "routes.json", "route:multiple-routes"), &multiCase); err != nil {
		t.Fatalf("decode route:multiple-routes: %v", err)
	}
	multiClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Enabled = new(true)
			cfg.Routes = []laravelgraphiql.RouteConfig{
				{
					URI:      "/graphiql",
					Name:     "graphiql.v1",
					Endpoint: multiCase.V1FetcherURL,
				},
				{
					URI:                  "/v2/graphiql",
					Name:                 "graphiql.v2",
					Endpoint:             multiCase.V2FetcherURL,
					SubscriptionEndpoint: multiCase.V2FetcherSubscriptionURL,
				},
			}
		})},
	})
	v1Resp := multiClient.Get("/graphiql").AssertStatus(multiCase.V1Status)
	if !strings.Contains(v1Resp.Body, `url: "/graphql",`) {
		t.Errorf("[%s] v1 body missing /graphql", multiCase.ID)
	}
	v2Resp := multiClient.Get("/v2/graphiql").AssertStatus(multiCase.V2Status)
	if !strings.Contains(v2Resp.Body, `url: "/v2/graphql",`) {
		t.Errorf("[%s] v2 body missing /v2/graphql", multiCase.ID)
	}
	if !strings.Contains(v2Resp.Body, `subscriptionUrl: "wss://example.com/v2/graphql",`) {
		t.Errorf("[%s] v2 body missing subscription URL", multiCase.ID)
	}

	// route:name-custom (covered in Go via urls.Route!)
	var nameCase struct {
		ID       string `json:"id"`
		NamedURL string `json:"named_url"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "routes.json", "route:name-custom"), &nameCase); err != nil {
		t.Fatalf("decode route:name-custom: %v", err)
	}
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "local",
			"APP_URL": "http://localhost",
		}),
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Routes = []laravelgraphiql.RouteConfig{
				{
					URI:      "/custom-ide",
					Name:     "custom.graphiql",
					Endpoint: "/graphql",
				},
			}
		})},
	})
	if err != nil {
		t.Fatalf("[%s] laravel.New: %v", nameCase.ID, err)
	}
	defer func() { _ = app.Close() }()

	gotURL, err := urls.Route(app.Context(context.Background()), "custom.graphiql")
	if err != nil {
		t.Fatalf("[%s] urls.Route(custom.graphiql): %v", nameCase.ID, err)
	}
	if gotURL != nameCase.NamedURL {
		t.Errorf("[%s] urls.Route = %q, want %q", nameCase.ID, gotURL, nameCase.NamedURL)
	}
}

func TestRouteMiddlewareCSPNonceAndWebCSRFEndToEnd(t *testing.T) {
	t.Parallel()

	// route:middleware-attached
	var mwCase struct {
		ID             string `json:"id"`
		ResponseStatus int    `json:"response_status"`
		MarkerHeader   string `json:"marker_header"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "routes.json", "route:middleware-attached"), &mwCase); err != nil {
		t.Fatalf("decode route:middleware-attached: %v", err)
	}

	nonceValue := "testNonce+/=123456"
	markerMW := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		res := next(r.WithContext(vite.WithCSPNonce(r.Context(), nonceValue)))
		return res.WithHeader("X-Marker", mwCase.MarkerHeader)
	})

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Enabled = new(true)
			cfg.Routes = []laravelgraphiql.RouteConfig{
				{
					URI:        "/graphiql",
					Name:       "graphiql",
					Endpoint:   "/graphql",
					Group:      laravelgraphiql.RouteGroupWeb,
					Middleware: []web.Middleware{markerMW},
					CSRF:       true,
					Headers:    map[string]string{"X-Client": "ide"},
				},
			}
		})},
	})

	resp := client.Get("/graphiql").AssertStatus(mwCase.ResponseStatus)
	if got := resp.Header.Get("X-Marker"); got != mwCase.MarkerHeader {
		t.Errorf("[%s] X-Marker header = %q, want %q", mwCase.ID, got, mwCase.MarkerHeader)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("[%s] Cache-Control = %q, want private, no-store", mwCase.ID, cc)
	}
	if got := countParsedTagNonces(t, resp.Body, nonceValue); got != 8 {
		t.Errorf("[%s] expected 8 parsed HTML tag nonce attributes, got %d", mwCase.ID, got)
	}
	if !strings.Contains(resp.Body, `<meta name="csrf-token" content="`) {
		t.Errorf("[%s] missing csrf-token meta tag on web+CSRF route", mwCase.ID)
	}
	if !strings.Contains(resp.Body, `"X-CSRF-TOKEN": document.querySelector('meta[name="csrf-token"]')?.content ?? ''`) {
		t.Errorf("[%s] missing CSRF fetcher header on web+CSRF route", mwCase.ID)
	}
	if !strings.Contains(resp.Body, `"X-Client": "ide"`) {
		t.Errorf("[%s] missing custom static header", mwCase.ID)
	}

	// CSRF enabled on a bare route without session middleware must fail closed (500).
	noSessionClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Enabled = new(true)
			cfg.Routes = []laravelgraphiql.RouteConfig{
				{
					URI:      "/graphiql",
					Endpoint: "/graphql",
					Group:    laravelgraphiql.RouteGroupBare,
					CSRF:     true,
				},
			}
		})},
	})
	noSessionClient.Get("/graphiql").AssertStatus(http.StatusInternalServerError)
}

func TestRoutePrefixDomainAndPathNormalization(t *testing.T) {
	t.Parallel()

	// route:prefix (diverged: bound per-route handler serves 200 on /admin/graphiql)
	var prefixCase struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "routes.json", "route:prefix"), &prefixCase); err != nil {
		t.Fatalf("decode route:prefix: %v", err)
	}
	prefixClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Enabled = new(true)
			cfg.Routes = []laravelgraphiql.RouteConfig{
				{
					URI:      "/graphiql",
					Prefix:   "admin",
					Name:     "graphiql",
					Endpoint: "/admin/graphql",
				},
			}
		})},
	})
	prefixedResp := prefixClient.Get("/admin/graphiql").AssertOK()
	if !strings.Contains(prefixedResp.Body, `url: "/admin/graphql",`) {
		t.Errorf("[%s] prefixed route body missing /admin/graphql", prefixCase.ID)
	}

	// route:domain
	var domainCase struct {
		ID                 string `json:"id"`
		MatchingHostStatus int    `json:"matching_host_status"`
		OtherHostStatus    int    `json:"other_host_status"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "routes.json", "route:domain"), &domainCase); err != nil {
		t.Fatalf("decode route:domain: %v", err)
	}
	domainClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Enabled = new(true)
			cfg.Routes = []laravelgraphiql.RouteConfig{
				{
					URI:      "/graphiql",
					Domain:   "graphql.example.com",
					Name:     "graphiql",
					Endpoint: "/graphql",
				},
			}
		})},
	})
	domainClient.Get("http://graphql.example.com/graphiql").AssertStatus(domainCase.MatchingHostStatus)
	domainClient.Get("http://other.example.com/graphiql").AssertStatus(domainCase.OtherHostStatus)

	// route:path-root
	var rootCase struct {
		ID             string `json:"id"`
		ResponseStatus int    `json:"response_status"`
		FetcherURL     string `json:"fetcher_url"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "routes.json", "route:path-root"), &rootCase); err != nil {
		t.Fatalf("decode route:path-root: %v", err)
	}
	rootClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Enabled = new(true)
			cfg.Routes = []laravelgraphiql.RouteConfig{
				{
					URI:      "/",
					Name:     "graphiql.root",
					Endpoint: rootCase.FetcherURL,
				},
			}
		})},
	})
	rootResp := rootClient.Get("/").AssertStatus(rootCase.ResponseStatus)
	if !strings.Contains(rootResp.Body, `url: "/graphql",`) {
		t.Errorf("[%s] root route missing /graphql", rootCase.ID)
	}

	// route:path-trailing-slash & route:path-unconfigured-404
	var slashCase struct {
		ID             string `json:"id"`
		ResponseStatus int    `json:"response_status"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "routes.json", "route:path-trailing-slash"), &slashCase); err != nil {
		t.Fatalf("decode route:path-trailing-slash: %v", err)
	}
	var unknownCase struct {
		ID          string `json:"id"`
		RequestPath string `json:"request_path"`
		Error       struct {
			Status int `json:"status"`
		} `json:"error"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "routes.json", "route:path-unconfigured-404"), &unknownCase); err != nil {
		t.Fatalf("decode route:path-unconfigured-404: %v", err)
	}
	normClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Enabled = new(true)
			cfg.Routes = []laravelgraphiql.RouteConfig{
				{
					URI:      "/graphiql/",
					Name:     "graphiql",
					Endpoint: "/graphql",
				},
			}
		})},
	})
	normClient.Get("/graphiql").AssertStatus(slashCase.ResponseStatus)
	normClient.Get("/graphiql/").AssertStatus(slashCase.ResponseStatus)
	normClient.Get(unknownCase.RequestPath).AssertStatus(unknownCase.Error.Status)

	// Verify programmatic RouteForPath normalization and ErrRouteNotFound.
	app, err := laravel.New(laravel.Options{
		Env:      config.NewEnv(map[string]string{"APP_ENV": "local"}),
		Packages: []laravel.Package{laravelgraphiql.New()},
	})
	if err != nil {
		t.Fatalf("laravel.New: %v", err)
	}
	defer func() { _ = app.Close() }()
	svc := laravelgraphiql.From(app.Context(context.Background()))
	if _, err := svc.RouteForPath("graphiql/"); err != nil {
		t.Errorf("RouteForPath(graphiql/) failed: %v", err)
	}
	if _, err := svc.RouteForPath(unknownCase.RequestPath); !errors.Is(err, laravelgraphiql.ErrRouteNotFound) {
		t.Errorf("[%s] RouteForPath(%q) = %v, want ErrRouteNotFound", unknownCase.ID, unknownCase.RequestPath, err)
	}
}

func TestCustomViewOverrideAndVendorPublish(t *testing.T) {
	t.Parallel()

	// render:custom-view-override
	var overrideCase struct {
		ID     string `json:"id"`
		Status int    `json:"status"`
		Body   string `json:"body"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "render.json", "render:custom-view-override"), &overrideCase); err != nil {
		t.Fatalf("decode render:custom-view-override: %v", err)
	}

	viewsOverride := fstest.MapFS{
		"vendor/graphiql/index.html": &fstest.MapFile{
			Data: []byte("CUSTOM_VIEW url={{.URL}} sub={{.SubscriptionURL}}"),
		},
	}

	client := laraveltest.New(t, laravel.Options{
		Views: viewsOverride,
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Enabled = new(true)
			cfg.Routes = []laravelgraphiql.RouteConfig{
				{
					URI:                  "/graphiql",
					Name:                 "graphiql",
					Endpoint:             "/custom-graphql",
					SubscriptionEndpoint: "wss://example.com/ws",
				},
			}
		})},
	})
	resp := client.Get("/graphiql").AssertStatus(overrideCase.Status)
	if resp.Body != overrideCase.Body {
		t.Errorf("[%s] overridden view body = %q, want %q", overrideCase.ID, resp.Body, overrideCase.Body)
	}

	// provider:publishes-and-views — verify Laravel for Go's vendor:publish graphiql publishes index.html.
	var pubCase struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "routes.json", "provider:publishes-and-views"), &pubCase); err != nil {
		t.Fatalf("decode provider:publishes-and-views: %v", err)
	}
	tmpBase := t.TempDir()
	pubClient := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New()},
	}, laraveltest.Env(map[string]string{
		"APP_BASE_PATH": tmpBase,
	}))
	pubClient.Command("vendor:publish graphiql").AssertSuccessful()
	published, err := os.ReadFile(filepath.Join(tmpBase, "resources", "views", "vendor", "graphiql", "index.html"))
	if err != nil {
		t.Fatalf("[%s] published view missing: %v", pubCase.ID, err)
	}
	if string(published) != graphiql.DefaultTemplate {
		t.Errorf("[%s] published view content does not match DefaultTemplate", pubCase.ID)
	}
}

func TestLocalAssetsPublicPathLocalURLAndSymlinkRejection(t *testing.T) {
	t.Parallel()

	// asset:public-path
	var publicPathCase struct {
		ID                 string `json:"id"`
		Input              string `json:"input"`
		RelativeToBasePath string `json:"relative_to_base_path"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "assets.json", "asset:public-path"), &publicPathCase); err != nil {
		t.Fatalf("decode asset:public-path: %v", err)
	}
	base := t.TempDir()
	gotPath, err := laravelgraphiql.PublicPath(base, publicPathCase.Input)
	if err != nil {
		t.Fatalf("[%s] PublicPath: %v", publicPathCase.ID, err)
	}
	wantPath := filepath.Join(base, filepath.FromSlash(publicPathCase.RelativeToBasePath))
	if gotPath != wantPath {
		t.Errorf("[%s] PublicPath = %q, want %q", publicPathCase.ID, gotPath, wantPath)
	}
	if _, err := laravelgraphiql.PublicPath(base, "../etc/passwd"); !errors.Is(err, graphiql.ErrInvalidLocalAssetPath) {
		t.Errorf("[%s] PublicPath traversal error = %v, want ErrInvalidLocalAssetPath", publicPathCase.ID, err)
	}

	// asset:local-url
	var localURLCase struct {
		ID            string `json:"id"`
		Input         string `json:"input"`
		HTTPLocalhost string `json:"http_localhost"`
		HTTPSCustom   string `json:"https_custom"`
		AssetURLRoot  string `json:"asset_url_root"`
		WithAssetURL  string `json:"with_asset_url"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "assets.json", "asset:local-url"), &localURLCase); err != nil {
		t.Fatalf("decode asset:local-url: %v", err)
	}
	u1, err := laravelgraphiql.LocalURLWithOrigin("http://localhost", localURLCase.Input)
	if err != nil || u1.String() != localURLCase.HTTPLocalhost {
		t.Errorf("[%s] http_localhost = (%q, %v), want %q", localURLCase.ID, u1.String(), err, localURLCase.HTTPLocalhost)
	}
	u2, err := laravelgraphiql.LocalURLWithOrigin("https://api.example.com", localURLCase.Input)
	if err != nil || u2.String() != localURLCase.HTTPSCustom {
		t.Errorf("[%s] https_custom = (%q, %v), want %q", localURLCase.ID, u2.String(), err, localURLCase.HTTPSCustom)
	}
	u3, err := laravelgraphiql.LocalURLWithOrigin(localURLCase.AssetURLRoot, localURLCase.Input)
	if err != nil || u3.String() != localURLCase.WithAssetURL {
		t.Errorf("[%s] with_asset_url = (%q, %v), want %q", localURLCase.ID, u3.String(), err, localURLCase.WithAssetURL)
	}

	// Verify RootRelativeLocalAssets mode and symlink rejection in public/vendor/graphiql/.
	assetDir := filepath.Join(base, "public", "vendor", "graphiql")
	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(assetDir, "react.production.min.js"), []byte("ok"), 0o644); err != nil {
		t.Fatalf("write local react: %v", err)
	}
	outsideFile := filepath.Join(base, "secret.js")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(assetDir, "graphiql.js")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV":       "local",
			"APP_URL":       "http://localhost",
			"APP_BASE_PATH": base,
		}),
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.RootRelativeLocalAssets = true
		})},
	})
	if err != nil {
		t.Fatalf("laravel.New: %v", err)
	}
	defer func() { _ = app.Close() }()

	cfg := laravelgraphiql.From(app.Context(context.Background())).Config()
	resolved, err := laravelgraphiql.AvailableAssetsForConfig(app.Context(context.Background()), graphiql.DefaultAssets(), cfg, base)
	if err != nil {
		t.Fatalf("AvailableAssetsForConfig: %v", err)
	}
	if resolved.ReactJS.URL.String() != "/vendor/graphiql/react.production.min.js" {
		t.Errorf("RootRelativeLocalAssets ReactJS = %q, want root-relative path", resolved.ReactJS.URL.String())
	}
	// Symlinked graphiql.js must be ignored and fall back to pinned CDN with SRI!
	if resolved.GraphiQLJS.URL.String() != graphiql.GraphiQLJSCDNURL {
		t.Errorf("symlinked graphiql.js should fall back to CDN, got %q", resolved.GraphiQLJS.URL.String())
	}
}

func testAssetPayloads(t *testing.T) (map[string][]byte, map[graphiql.AssetKind]graphiql.SRIHash) {
	t.Helper()
	payloads := make(map[string][]byte, 7)
	hashes := make(map[graphiql.AssetKind]graphiql.SRIHash, 7)
	for _, kind := range graphiql.DownloadOrder() {
		body := []byte("/* asset:" + kind.LocalPath() + " */")
		payloads["/"+kind.LocalPath()] = body
		h, err := graphiql.ComputeSRIHash(graphiql.SHA384, body)
		if err != nil {
			t.Fatalf("ComputeSRIHash: %v", err)
		}
		hashes[kind] = h
	}
	return payloads, hashes
}

func assetsFromBaseURL(baseURL string, hashes map[graphiql.AssetKind]graphiql.SRIHash) graphiql.Assets {
	var a graphiql.Assets
	for _, kind := range graphiql.DownloadOrder() {
		u := graphiql.MustParseAssetURL(baseURL + "/" + kind.LocalPath())
		co := graphiql.CrossOriginAnonymous
		if kind == graphiql.AssetFavicon {
			co = graphiql.CrossOriginNone
		}
		a.Set(kind, graphiql.NewAssetWithSRI(u, hashes[kind], co))
	}
	return a
}

func TestDownloadAssetsCommandVerificationAndRetries(t *testing.T) {
	t.Parallel()

	var cmdFixture struct {
		ID             string   `json:"id"`
		Name           string   `json:"name"`
		Description    string   `json:"description"`
		DownloadOrder  []string `json:"download_order"`
		TimeoutSeconds int      `json:"timeout_seconds"`
		RetryBackoffMs []int    `json:"retry_backoff_ms"`
	}
	if err := json.Unmarshal(loadAdapterFixtureCase(t, "assets.json", "command:download-assets-metadata"), &cmdFixture); err != nil {
		t.Fatalf("decode command:download-assets-metadata: %v", err)
	}

	def := laravelgraphiql.DefaultConfig()
	if def.DownloadTimeout != time.Duration(cmdFixture.TimeoutSeconds)*time.Second {
		t.Errorf("[%s] default DownloadTimeout = %v, want %ds", cmdFixture.ID, def.DownloadTimeout, cmdFixture.TimeoutSeconds)
	}
	var gotBackoffMs []int
	for _, d := range def.DownloadRetryBackoff {
		gotBackoffMs = append(gotBackoffMs, int(d.Milliseconds()))
	}
	if !slices.Equal(gotBackoffMs, cmdFixture.RetryBackoffMs) {
		t.Errorf("[%s] default RetryBackoff = %v, want %v", cmdFixture.ID, gotBackoffMs, cmdFixture.RetryBackoffMs)
	}

	var cmd laravelgraphiql.DownloadAssetsCommand
	if cmd.Name() != cmdFixture.Name || cmd.Description() != cmdFixture.Description {
		t.Errorf("[%s] command metadata = (%q, %q), want (%q, %q)", cmdFixture.ID, cmd.Name(), cmd.Description(), cmdFixture.Name, cmdFixture.Description)
	}

	payloads, hashes := testAssetPayloads(t)
	var firstAssetAttempts atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/"+graphiql.ReactJSLocalPath && firstAssetAttempts.Add(1) == 1 {
			http.Error(w, "temporary upstream failure with sensitive secret body", http.StatusServiceUnavailable)
			return
		}
		body, ok := payloads[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	base := t.TempDir()
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Assets = assetsFromBaseURL(srv.URL, hashes)
			cfg.DownloadHTTPClient = srv.Client()
			cfg.DownloadRetryBackoff = []time.Duration{5 * time.Millisecond, 5 * time.Millisecond}
		})},
	}, laraveltest.Env(map[string]string{
		"APP_BASE_PATH": base,
	}))

	client.Command("graphiql:download-assets").AssertSuccessful()
	if firstAssetAttempts.Load() != 2 {
		t.Errorf("[%s] expected 2 attempts on retried first asset, got %d", cmdFixture.ID, firstAssetAttempts.Load())
	}

	for _, localPath := range cmdFixture.DownloadOrder {
		full := filepath.Join(base, "public", filepath.FromSlash(localPath))
		got, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("[%s] missing downloaded file %s: %v", cmdFixture.ID, localPath, err)
		}
		if !bytes.Equal(got, payloads["/"+localPath]) {
			t.Errorf("[%s] file %s contents mismatch", cmdFixture.ID, localPath)
		}
	}
}

func TestDownloadAssetsSecurityControls(t *testing.T) {
	t.Parallel()

	payloads, hashes := testAssetPayloads(t)

	t.Run("preflight-rejects-missing-sri-before-network", func(t *testing.T) {
		t.Parallel()
		var hits atomic.Int32
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hits.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		assets := assetsFromBaseURL(srv.URL, hashes)
		// Clear integrity on the last asset (favicon) — preflight must reject before hitting ReactJS.
		assets.Favicon = graphiql.NewAsset(assets.Favicon.URL)
		cfg := laravelgraphiql.DefaultConfig()
		cfg.Assets = assets
		cfg.DownloadHTTPClient = srv.Client()
		cfg.DownloadRetryBackoff = []time.Duration{}

		_, err := laravelgraphiql.DownloadAssets(context.Background(), cfg, t.TempDir())
		if !errors.Is(err, laravelgraphiql.ErrMissingIntegrityHash) {
			t.Fatalf("error = %v, want ErrMissingIntegrityHash", err)
		}
		if hits.Load() != 0 {
			t.Errorf("expected 0 HTTP requests on SRI preflight failure, got %d", hits.Load())
		}
	})

	t.Run("rejects-http-url-by-default-and-sanitizes-diagnostics", func(t *testing.T) {
		t.Parallel()
		assets := assetsFromBaseURL("http://user:supersecret@127.0.0.1:18080", hashes)
		assets.ReactJS.URL = graphiql.MustParseAssetURL("http://user:supersecret@127.0.0.1:18080/react.js?token=leakme#frag")
		cfg := laravelgraphiql.DefaultConfig()
		cfg.Assets = assets
		cfg.DownloadRetryBackoff = []time.Duration{}

		_, err := laravelgraphiql.DownloadAssets(context.Background(), cfg, t.TempDir())
		if !errors.Is(err, laravelgraphiql.ErrInsecureDownloadURL) {
			t.Fatalf("error = %v, want ErrInsecureDownloadURL", err)
		}
		for _, secret := range []string{"supersecret", "leakme", "frag"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("error leaked URL credential/query/fragment %q: %v", secret, err)
			}
		}
	})

	t.Run("rejects-sri-mismatch-without-writing-file", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/"+graphiql.ReactJSLocalPath {
				_, _ = w.Write([]byte("tampered javascript"))
				return
			}
			_, _ = w.Write(payloads[r.URL.Path])
		}))
		defer srv.Close()

		base := t.TempDir()
		cfg := laravelgraphiql.DefaultConfig()
		cfg.Assets = assetsFromBaseURL(srv.URL, hashes)
		cfg.DownloadHTTPClient = srv.Client()
		cfg.DownloadRetryBackoff = []time.Duration{}

		_, err := laravelgraphiql.DownloadAssets(context.Background(), cfg, base)
		if !errors.Is(err, graphiql.ErrIntegrityMismatch) {
			t.Fatalf("error = %v, want ErrIntegrityMismatch", err)
		}
		if _, statErr := os.Stat(filepath.Join(base, "public", filepath.FromSlash(graphiql.ReactJSLocalPath))); !errors.Is(statErr, fs.ErrNotExist) {
			t.Errorf("tampered file must not be written to disk")
		}
	})

	t.Run("rejects-oversize-response-without-retry", func(t *testing.T) {
		t.Parallel()
		var hits atomic.Int32
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hits.Add(1)
			_, _ = w.Write(bytes.Repeat([]byte("A"), 2048))
		}))
		defer srv.Close()

		cfg := laravelgraphiql.DefaultConfig()
		cfg.Assets = assetsFromBaseURL(srv.URL, hashes)
		cfg.DownloadHTTPClient = srv.Client()
		cfg.MaxDownloadBytes = 1024
		cfg.DownloadRetryBackoff = []time.Duration{5 * time.Millisecond}

		_, err := laravelgraphiql.DownloadAssets(context.Background(), cfg, t.TempDir())
		if !errors.Is(err, laravelgraphiql.ErrDownloadTooLarge) {
			t.Fatalf("error = %v, want ErrDownloadTooLarge", err)
		}
		if hits.Load() != 1 {
			t.Errorf("oversize error should not be retried; hits = %d", hits.Load())
		}
	})

	t.Run("status-only-error-hides-remote-body", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "INTERNAL_SECRET_BODY_DO_NOT_ECHO", http.StatusBadGateway)
		}))
		defer srv.Close()

		cfg := laravelgraphiql.DefaultConfig()
		cfg.Assets = assetsFromBaseURL(srv.URL, hashes)
		cfg.DownloadHTTPClient = srv.Client()
		cfg.DownloadRetryBackoff = []time.Duration{}

		_, err := laravelgraphiql.DownloadAssets(context.Background(), cfg, t.TempDir())
		if !errors.Is(err, laravelgraphiql.ErrDownloadFailed) {
			t.Fatalf("error = %v, want ErrDownloadFailed", err)
		}
		if !strings.Contains(err.Error(), "502") {
			t.Errorf("expected HTTP status 502 in error: %v", err)
		}
		if strings.Contains(err.Error(), "INTERNAL_SECRET_BODY_DO_NOT_ECHO") {
			t.Errorf("error echoed remote response body: %v", err)
		}
	})

	t.Run("blocks-redirects-by-default-and-enforces-allowlist-and-hop-limit", func(t *testing.T) {
		t.Parallel()
		targetSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(payloads[r.URL.Path])
		}))
		defer targetSrv.Close()

		redirSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, targetSrv.URL+r.URL.Path, http.StatusFound)
		}))
		defer redirSrv.Close()

		// Combine certs from both TLS servers in one client.
		pool := redirSrv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs.Clone()
		pool.AddCert(targetSrv.Certificate())
		combinedClient := &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: redirSrv.Client().Transport.(*http.Transport).TLSClientConfig.Clone(),
			},
		}
		combinedClient.Transport.(*http.Transport).TLSClientConfig.RootCAs = pool

		// 1) Default policy refuses redirect and never leaks Location query/userinfo.
		signedRedirectSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://user:locpass@evil.example"+r.URL.Path+"?sig=locsecret#locfrag", http.StatusFound)
		}))
		defer signedRedirectSrv.Close()
		cfgBlocked := laravelgraphiql.DefaultConfig()
		cfgBlocked.Assets = assetsFromBaseURL(signedRedirectSrv.URL, hashes)
		cfgBlocked.DownloadHTTPClient = signedRedirectSrv.Client()
		cfgBlocked.DownloadRetryBackoff = []time.Duration{}
		if _, err := laravelgraphiql.DownloadAssets(context.Background(), cfgBlocked, t.TempDir()); !errors.Is(err, laravelgraphiql.ErrRedirectBlocked) {
			t.Fatalf("default redirect error = %v, want ErrRedirectBlocked", err)
		} else {
			for _, secret := range []string{"locpass", "locsecret", "locfrag"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("blocked redirect error leaked %q: %v", secret, err)
				}
			}
		}

		// 2) Allowlisted redirect strips Referer, Cookie (even if caller client had a Jar),
		// Authorization, Proxy-Authorization, and redirect URL userinfo on EVERY arriving request.
		type observedReq struct {
			path    string
			headers http.Header
		}
		var (
			observedMu sync.Mutex
			observed   []observedReq
		)
		isolatedTarget := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			observedMu.Lock()
			observed = append(observed, observedReq{path: r.URL.Path, headers: r.Header.Clone()})
			observedMu.Unlock()
			_, _ = w.Write(payloads[r.URL.Path])
		}))
		defer isolatedTarget.Close()

		targetHost, targetPort, err := net.SplitHostPort(strings.TrimPrefix(isolatedTarget.URL, "https://"))
		if err != nil {
			t.Fatalf("split host: %v", err)
		}
		credRedirectSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://rediruser:redirpass@"+net.JoinHostPort(targetHost, targetPort)+r.URL.Path, http.StatusFound)
		}))
		defer credRedirectSrv.Close()

		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatalf("cookiejar.New: %v", err)
		}
		parsedTargetURL, _ := url.Parse(isolatedTarget.URL)
		jar.SetCookies(parsedTargetURL, []*http.Cookie{{Name: "session", Value: "jar-secret-cookie"}})

		isoPool := credRedirectSrv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs.Clone()
		isoPool.AddCert(isolatedTarget.Certificate())
		isoClient := &http.Client{
			Jar: jar,
			Transport: &http.Transport{
				TLSClientConfig: credRedirectSrv.Client().Transport.(*http.Transport).TLSClientConfig.Clone(),
			},
		}
		isoClient.Transport.(*http.Transport).TLSClientConfig.RootCAs = isoPool

		signedAssets := assetsFromBaseURL(credRedirectSrv.URL, hashes)
		signedAssets.ReactJS.URL = graphiql.MustParseAssetURL(credRedirectSrv.URL + "/" + graphiql.ReactJSLocalPath + "?signed=origin-secret-token")

		cfgAllowed := laravelgraphiql.DefaultConfig()
		cfgAllowed.Assets = signedAssets
		cfgAllowed.DownloadHTTPClient = isoClient
		cfgAllowed.AllowedDownloadRedirectHosts = []string{targetHost}
		cfgAllowed.DownloadRetryBackoff = []time.Duration{}

		report, err := laravelgraphiql.DownloadAssets(context.Background(), cfgAllowed, t.TempDir())
		if err != nil {
			t.Fatalf("allowlisted redirect failed: %v", err)
		}
		if len(report.Files) != 7 {
			t.Errorf("expected 7 downloaded files, got %d", len(report.Files))
		}
		observedMu.Lock()
		gotObserved := slices.Clone(observed)
		observedMu.Unlock()
		if len(gotObserved) != 7 {
			t.Fatalf("target server observed %d redirected requests, want 7", len(gotObserved))
		}
		sawSignedReact := false
		for _, obs := range gotObserved {
			if obs.path == "/"+graphiql.ReactJSLocalPath {
				sawSignedReact = true
			}
			for _, forbidden := range []string{"Referer", "Cookie", "Authorization", "Proxy-Authorization"} {
				if val := obs.headers.Get(forbidden); val != "" {
					t.Errorf("allowlisted redirect for %s sent forbidden header %s=%q", obs.path, forbidden, val)
				}
			}
		}
		if !sawSignedReact {
			t.Errorf("expected target server to observe signed ReactJS redirect request")
		}

		// Also verify unused combinedClient/redirSrv path blocks default redirects.
		cfgBlockedOrig := laravelgraphiql.DefaultConfig()
		cfgBlockedOrig.Assets = assetsFromBaseURL(redirSrv.URL, hashes)
		cfgBlockedOrig.DownloadHTTPClient = combinedClient
		cfgBlockedOrig.DownloadRetryBackoff = []time.Duration{}
		if _, err := laravelgraphiql.DownloadAssets(context.Background(), cfgBlockedOrig, t.TempDir()); !errors.Is(err, laravelgraphiql.ErrRedirectBlocked) {
			t.Fatalf("redirSrv blocked error = %v, want ErrRedirectBlocked", err)
		}

		// 3) Exceeding 5 redirect hops fails even on allowlisted host.
		var hopSrv *httptest.Server
		hopSrv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, hopSrv.URL+r.URL.Path, http.StatusFound)
		}))
		defer hopSrv.Close()
		hopHost, _, _ := net.SplitHostPort(strings.TrimPrefix(hopSrv.URL, "https://"))
		cfgHops := laravelgraphiql.DefaultConfig()
		cfgHops.Assets = assetsFromBaseURL(hopSrv.URL, hashes)
		cfgHops.DownloadHTTPClient = hopSrv.Client()
		cfgHops.AllowedDownloadRedirectHosts = []string{hopHost}
		cfgHops.DownloadRetryBackoff = []time.Duration{}
		if _, err := laravelgraphiql.DownloadAssets(context.Background(), cfgHops, t.TempDir()); !errors.Is(err, laravelgraphiql.ErrRedirectBlocked) {
			t.Fatalf("excessive redirect hops error = %v, want ErrRedirectBlocked", err)
		}
	})

	t.Run("enforces-whole-attempt-deadline-on-slow-drip-body", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("partial"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}))
		defer srv.Close()

		cfg := laravelgraphiql.DefaultConfig()
		cfg.Assets = assetsFromBaseURL(srv.URL, hashes)
		cfg.DownloadHTTPClient = srv.Client()
		cfg.DownloadTimeout = 80 * time.Millisecond
		cfg.DownloadRetryBackoff = []time.Duration{}

		_, err := laravelgraphiql.DownloadAssets(context.Background(), cfg, t.TempDir())
		if !errors.Is(err, laravelgraphiql.ErrDownloadFailed) || !strings.Contains(err.Error(), "timed out") {
			t.Fatalf("slow-drip error = %v, want timed out ErrDownloadFailed", err)
		}
	})

	t.Run("refuses-symlinked-public-directory-and-target-file", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(payloads[r.URL.Path])
		}))
		defer srv.Close()

		// Symlinked public/ directory.
		base1 := t.TempDir()
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(base1, "public")); err != nil {
			t.Fatalf("symlink public: %v", err)
		}
		cfg := laravelgraphiql.DefaultConfig()
		cfg.Assets = assetsFromBaseURL(srv.URL, hashes)
		cfg.DownloadHTTPClient = srv.Client()
		cfg.DownloadRetryBackoff = []time.Duration{}

		if _, err := laravelgraphiql.DownloadAssets(context.Background(), cfg, base1); !errors.Is(err, laravelgraphiql.ErrSymlinkViolation) {
			t.Fatalf("symlinked public/ error = %v, want ErrSymlinkViolation", err)
		}

		// Symlinked leaf file inside public/vendor/graphiql/.
		base2 := t.TempDir()
		leafDir := filepath.Join(base2, "public", "vendor", "graphiql")
		if err := os.MkdirAll(leafDir, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		outsideTarget := filepath.Join(outside, "victim.js")
		if err := os.WriteFile(outsideTarget, []byte("untouched"), 0o644); err != nil {
			t.Fatalf("write victim: %v", err)
		}
		if err := os.Symlink(outsideTarget, filepath.Join(leafDir, "react.production.min.js")); err != nil {
			t.Fatalf("symlink leaf: %v", err)
		}
		if _, err := laravelgraphiql.DownloadAssets(context.Background(), cfg, base2); !errors.Is(err, laravelgraphiql.ErrSymlinkViolation) {
			t.Fatalf("symlinked target file error = %v, want ErrSymlinkViolation", err)
		}
		victim, err := os.ReadFile(outsideTarget)
		if err != nil || string(victim) != "untouched" {
			t.Errorf("symlink target was modified: %q (%v)", string(victim), err)
		}
	})
}

func TestConfigValidationAndAPIAndCustomView(t *testing.T) {
	t.Parallel()

	// Invalid GRAPHIQL_ENABLED fails Laravel boot via config.Env.Err().
	_, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV":          "local",
			"GRAPHIQL_ENABLED": "definitely-not-a-bool",
		}),
		Packages: []laravel.Package{laravelgraphiql.New()},
	})
	if err == nil {
		t.Fatalf("expected invalid GRAPHIQL_ENABLED to fail boot")
	}

	// Duplicate route names fail validation.
	dupName := laravelgraphiql.DefaultConfig()
	dupName.Routes = []laravelgraphiql.RouteConfig{
		{URI: "/g1", Name: "same", Endpoint: "/graphql"},
		{URI: "/g2", Name: "same", Endpoint: "/graphql"},
	}
	if err := dupName.Validate(); !errors.Is(err, laravelgraphiql.ErrInvalidConfig) {
		t.Errorf("duplicate route names error = %v, want ErrInvalidConfig", err)
	}

	// Duplicate normalized route paths fail validation.
	dupPath := laravelgraphiql.DefaultConfig()
	dupPath.Routes = []laravelgraphiql.RouteConfig{
		{URI: "/graphiql", Name: "g1", Endpoint: "/graphql"},
		{URI: "graphiql/", Name: "g2", Endpoint: "/graphql"},
	}
	if err := dupPath.Validate(); !errors.Is(err, laravelgraphiql.ErrInvalidConfig) {
		t.Errorf("duplicate route paths error = %v, want ErrInvalidConfig", err)
	}

	// Custom route omitting Endpoint defaults to "/graphql".
	client := laraveltest.New(t, laravel.Options{
		Views: fstest.MapFS{
			"custom/ide.html": &fstest.MapFile{
				Data: []byte("ALT_VIEW={{.URL}}"),
			},
		},
		Packages: []laravel.Package{laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Enabled = new(true)
			cfg.Routes = []laravelgraphiql.RouteConfig{
				{
					URI:  "/default-ep",
					Name: "graphiql.default_ep",
				},
				{
					URI:      "/custom-view",
					Name:     "graphiql.custom_view",
					Endpoint: "/graphql",
					View:     "custom.ide",
				},
			}
		})},
	})
	defaultResp := client.Get("/default-ep").AssertOK()
	if !strings.Contains(defaultResp.Body, `url: "/graphql",`) {
		t.Errorf("custom route without explicit endpoint should default to /graphql")
	}
	altResp := client.Get("/custom-view").AssertOK()
	if altResp.Body != "ALT_VIEW=/graphql" {
		t.Errorf("custom view body = %q, want ALT_VIEW=/graphql", altResp.Body)
	}

	// ASSET_URL override in LocalURLForConfig and RouteByName lookup.
	base := t.TempDir()
	assetDir := filepath.Join(base, "public", "vendor", "graphiql")
	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(assetDir, "graphiql.js"), []byte("ok"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV":       "local",
			"APP_BASE_PATH": base,
			"ASSET_URL":     "https://assets.example.com/static",
		}),
		Packages: []laravel.Package{laravelgraphiql.New()},
	})
	if err != nil {
		t.Fatalf("laravel.New: %v", err)
	}
	defer func() { _ = app.Close() }()
	ctx := app.Context(context.Background())
	svc := laravelgraphiql.From(ctx)
	if rc, ok := svc.RouteByName("graphiql"); !ok || rc.URI != "/graphiql" {
		t.Errorf("RouteByName(graphiql) = (%+v, %v)", rc, ok)
	}
	resolved, err := laravelgraphiql.AvailableAssetsForConfig(ctx, graphiql.DefaultAssets(), svc.Config(), base)
	if err != nil {
		t.Fatalf("AvailableAssetsForConfig: %v", err)
	}
	if resolved.GraphiQLJS.URL.String() != "https://assets.example.com/static/vendor/graphiql/graphiql.js" {
		t.Errorf("ASSET_URL resolved GraphiQLJS = %q", resolved.GraphiQLJS.URL.String())
	}

	// ASSET_URL and LocalURLWithOrigin reject query, fragment (including bare trailing ? or #), and userinfo.
	for _, badBase := range []string{
		"https://assets.example.com/static?v=1",
		"https://assets.example.com/static?",
		"https://assets.example.com/static#frag",
		"https://assets.example.com/static#",
		"https://user:pass@assets.example.com/static",
	} {
		badCfg := laravelgraphiql.DefaultConfig()
		badCfg.AssetURL = badBase
		if err := badCfg.Validate(); !errors.Is(err, laravelgraphiql.ErrInvalidConfig) {
			t.Errorf("Config.Validate(AssetURL=%q) = %v, want ErrInvalidConfig", badBase, err)
		}
		if _, err := laravelgraphiql.LocalURLWithOrigin(badBase, graphiql.GraphiQLJSLocalPath); !errors.Is(err, graphiql.ErrInvalidAssetURL) {
			t.Errorf("LocalURLWithOrigin(%q) = %v, want ErrInvalidAssetURL", badBase, err)
		}
	}
}

func countParsedTagNonces(t *testing.T, docHTML, wantNonce string) int {
	t.Helper()
	root, err := html.Parse(strings.NewReader(docHTML))
	if err != nil {
		t.Fatalf("parse rendered HTML: %v", err)
	}
	count := 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && (n.Data == "style" || n.Data == "link" || n.Data == "script") {
			for _, attr := range n.Attr {
				if attr.Key == "nonce" && attr.Val == wantNonce {
					count++
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return count
}

func TestConfigAndRouteRedaction(t *testing.T) {
	t.Parallel()

	secretHeader := "Bearer secret-auth-value"
	epSecret := "route-ep-secret"
	epPass := "route-ep-pass"
	subSecret := "route-sub-secret"
	subPass := "route-sub-pass"

	rc := laravelgraphiql.DefaultRouteConfig()
	rc.Endpoint = "https://epuser:" + epPass + "@api.example.com/graphql?sig=" + epSecret + "#epfrag"
	rc.SubscriptionEndpoint = "wss://subuser:" + subPass + "@api.example.com/ws?sig=" + subSecret + "#subfrag"
	rc.Headers = map[string]string{"Authorization": secretHeader}

	cfg := laravelgraphiql.DefaultConfig()
	cfg.Routes = []laravelgraphiql.RouteConfig{rc}
	cfg.AssetURL = "https://user:pass@cdn.example.com/static?sig=secretquery#assetfrag"

	secrets := []string{secretHeader, epSecret, epPass, "epfrag", subSecret, subPass, "subfrag", "pass", "secretquery", "assetfrag"}
	checkSix := func(label string, v interface {
		String() string
		GoString() string
		MarshalText() ([]byte, error)
		MarshalJSON() ([]byte, error)
	}) {
		t.Helper()
		var logBuf bytes.Buffer
		slog.New(slog.NewTextHandler(&logBuf, nil)).Info("diag", "val", v)
		textBytes, err := v.MarshalText()
		if err != nil {
			t.Fatalf("%s MarshalText: %v", label, err)
		}
		jsonBytes, err := v.MarshalJSON()
		if err != nil {
			t.Fatalf("%s MarshalJSON: %v", label, err)
		}
		outputs := map[string]string{
			"String":      v.String(),
			"GoString":    v.GoString(),
			"Format":      fmt.Sprintf("%v %+v %#v", v, v, v),
			"LogValue":    logBuf.String(),
			"MarshalText": string(textBytes),
			"MarshalJSON": string(jsonBytes),
		}
		for method, out := range outputs {
			for _, secret := range secrets {
				if strings.Contains(out, secret) {
					t.Errorf("%s.%s leaked %q: %s", label, method, secret, out)
				}
			}
		}
	}

	checkSix("RouteConfig", rc)
	checkSix("Config", cfg)

	// Directly constructed RouteConfig/Config with malformed triple-slash URLs must also fail closed across all 6 methods.
	malformedRC := laravelgraphiql.RouteConfig{
		URI:                  "/graphiql",
		Endpoint:             "https:///user:eppass@api.example.com/graphql?token=epsecret",
		SubscriptionEndpoint: "wss:///user:subpass@ws.example.com/graphql?key=subsecret",
	}
	malformedCfg := laravelgraphiql.DefaultConfig()
	malformedCfg.Routes = []laravelgraphiql.RouteConfig{malformedRC}
	checkSix("malformed RouteConfig", malformedRC)
	checkSix("malformed Config", malformedCfg)
	if !strings.Contains(malformedRC.String(), "[REDACTED URL]") {
		t.Errorf("malformed RouteConfig.String() did not fail closed: %q", malformedRC.String())
	}
}

func TestGraphiQLAssetBase(t *testing.T) {
	const vite = "https://vite.example.com"
	for _, tc := range []struct{ name, base, override, want string }{
		{"inherit", "", "", vite},
		{"separate", "https://ide.example.com/static", "", "https://ide.example.com/static"},
		{"clear", "", "", ""},
		{"callback", "https://ide.example.com", "https://app.example.com", "https://app.example.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{"APP_ENV": "local", "APP_BASE_PATH": t.TempDir(), "ASSET_URL": vite}
			if tc.name != "inherit" {
				values["GRAPHIQL_ASSET_URL"] = tc.base
			}
			app, err := laravel.New(laravel.Options{Env: config.NewEnv(values), Packages: []laravel.Package{laravelgraphiql.New(func(c *laravelgraphiql.Config) {
				c.RootRelativeLocalAssets = true
				if tc.override != "" {
					c.AssetURL = tc.override
				}
			})}})
			if err != nil {
				t.Fatal(err)
			}
			defer app.Close()
			ctx := app.Context(t.Context())
			if got := config.From(ctx).App.AssetURL; got != vite {
				t.Fatalf("Vite asset base %q", got)
			}
			cfg := laravelgraphiql.From(ctx).Config()
			u, err := laravelgraphiql.LocalURLForConfig(ctx, cfg, graphiql.GraphiQLJSLocalPath)
			if err != nil || u.String() != tc.want+"/vendor/graphiql/graphiql.js" {
				t.Fatalf("local URL %q: %v", u.String(), err)
			}
		})
	}
}
