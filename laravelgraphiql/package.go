// Package laravelgraphiql integrates mll-lab/laravel-graphiql with Laravel for
// Go: configurable GraphiQL IDE routes, opt-in environment gating outside
// local, per-request CSP nonces via vite.CSPNonce, CSRF header forwarding,
// namespaced graphiql::index views (with vendor:publish support), local asset
// resolution, and the graphiql:download-assets console command.
//
// Install it with laravel.Options.Packages. The framework-free HTML renderer,
// URL validation, and SRI primitives live in the root package graphiql.
//
// Community package, not affiliated with Laravel.
//
// PHP equivalents:
//   - MLL\GraphiQL\GraphiQLServiceProvider
//   - MLL\GraphiQL\GraphiQLController
//   - MLL\GraphiQL\GraphiQLAsset
//   - MLL\GraphiQL\DownloadAssetsCommand
package laravelgraphiql

import (
	"context"
	"errors"
	"fmt"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/vite"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-graphiql"
)

// Package installs GraphiQL routes, views, and the graphiql:download-assets
// command in a Laravel for Go application. Its zero value installs defaults;
// pass configure callbacks to [New] to customize settings in code.
//
// Package is safe to reuse across parallel test applications because Register
// builds isolated state for each application.
//
// PHP equivalent: MLL\GraphiQL\GraphiQLServiceProvider.
type Package struct {
	configure []func(cfg *Config)
}

// New returns a GraphiQL [laravel.Package]. Each configure callback modifies
// the configuration after environment variables (GRAPHIQL_ENABLED,
// GRAPHIQL_SUBSCRIPTION_ENDPOINT, ASSET_URL) have been read.
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register installs the GraphiQL service, the "graphiql" view namespace
// (providing graphiql::index and vendor:publish graphiql), the
// graphiql:download-assets command, and—when enabled for the application's
// environment—all configured GraphiQL GET routes.
func (p *Package) Register(app *laravel.Registrar) error {
	if p == nil {
		return errors.New("laravelgraphiql: the package is nil: create it with New")
	}

	cfg := DefaultConfig()
	cfg.readFrom(app.Env())
	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	basePath := app.Config().App.BasePath
	enabled := cfg.IsEnabled(app.Config().App.Env)

	svc := &Service{
		cfg:      cfg.clone(),
		basePath: basePath,
		enabled:  enabled,
	}

	app.Services(svc)
	app.Views("graphiql", defaultViewsFS())
	app.Commands(&DownloadAssetsCommand{
		cfg:      svc.cfg.clone(),
		basePath: basePath,
	})

	if !enabled {
		return nil
	}

	for _, rc := range svc.cfg.Routes {
		routeCfg := rc.clone()
		register := func(router *routing.Router, _ *config.Config) {
			scoped := router
			if routeCfg.Domain != "" {
				scoped = scoped.Domain(routeCfg.Domain)
			}
			if routeCfg.Prefix != "" {
				scoped = scoped.Prefix(NormalizeRoutePath("", routeCfg.Prefix))
			}
			if len(routeCfg.Middleware) > 0 {
				scoped = scoped.Middleware(routeCfg.Middleware...)
			}
			registered := scoped.Get(NormalizeRoutePath("", routeCfg.URI), svc.handler(routeCfg))
			if routeCfg.Name != "" {
				registered.Name(routeCfg.Name)
			}
		}

		switch routeCfg.Group {
		case RouteGroupWeb:
			app.Web(register)
		case RouteGroupAPI:
			app.API(register)
		default:
			app.Bare(register)
		}
	}

	return nil
}

// Service exposes the resolved, read-only GraphiQL configuration for an
// application. Retrieve it from a request or application context with [From].
type Service struct {
	cfg      Config
	basePath string
	enabled  bool
}

// From returns the [Service] registered on ctx's Laravel application.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

// Config returns a copy of the resolved [Config].
func (s *Service) Config() Config {
	return s.cfg.clone()
}

// Enabled reports whether GraphiQL routes were enabled for this application's
// environment.
func (s *Service) Enabled() bool {
	return s.enabled
}

// RouteByName looks up a configured route by its name.
func (s *Service) RouteByName(name string) (RouteConfig, bool) {
	return s.cfg.RouteByName(name)
}

// RouteForPath looks up a configured route by its normalized path, returning
// an error wrapping [ErrRouteNotFound] when no route matches.
func (s *Service) RouteForPath(path string) (RouteConfig, error) {
	normalized := NormalizeRoutePath("", path)
	if rc, ok := s.cfg.RouteForPath(normalized); ok {
		return rc, nil
	}
	return RouteConfig{}, fmt.Errorf("%w: no graphiql route config found for %q", ErrRouteNotFound, normalized)
}

func (s *Service) handler(routeCfg RouteConfig) web.Handler {
	return func(r *web.Request) *web.Response {
		return renderRoute(r, routeCfg, s.cfg, s.basePath)
	}
}

func renderRoute(r *web.Request, routeCfg RouteConfig, cfg Config, basePath string) *web.Response {
	configuredAssets := cfg.Assets
	if routeCfg.Assets != nil {
		configuredAssets = *routeCfg.Assets
	}
	resolvedAssets, err := AvailableAssetsForConfig(r, configuredAssets, cfg, basePath)
	if err != nil {
		return web.Fail(err)
	}

	opts := []graphiql.PageOption{
		graphiql.WithEndpoint(routeCfg.effectiveEndpoint()),
		graphiql.WithSubscriptionEndpoint(routeCfg.SubscriptionEndpoint),
		graphiql.WithTitle(routeCfg.effectiveTitle()),
		graphiql.WithLang(routeCfg.effectiveLang()),
		graphiql.WithAssets(resolvedAssets),
		graphiql.WithCSRFHeaderName(routeCfg.effectiveCSRFHeaderName()),
	}

	if nonce := vite.CSPNonce(r); nonce != "" {
		opts = append(opts, graphiql.WithCSPNonce(nonce))
	}

	for name, value := range routeCfg.Headers {
		opts = append(opts, graphiql.WithHeader(name, value))
	}

	if routeCfg.CSRF {
		if !r.HasSession() {
			return web.Fail(errors.New("laravelgraphiql: CSRF enabled on GraphiQL route without session middleware (use RouteGroupWeb or attach session middleware)"))
		}
		token := r.Session().Token()
		if token == "" {
			return web.Fail(errors.New("laravelgraphiql: active session returned an empty CSRF token"))
		}
		opts = append(opts, graphiql.WithCSRFToken(token))
	}

	pageOpts, err := graphiql.NewPageOptions(opts...)
	if err != nil {
		return web.Fail(err)
	}
	data, err := pageOpts.BuildTemplateData()
	if err != nil {
		return web.Fail(err)
	}

	res := web.View(routeCfg.effectiveView(), data)
	if data.CSPNonce != "" || routeCfg.CSRF || len(routeCfg.Headers) > 0 {
		res = res.WithHeader("Cache-Control", "private, no-store")
	}
	return res
}
