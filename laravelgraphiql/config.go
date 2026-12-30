// Provenance: ported from src/graphiql.php in mll-lab/laravel-graphiql v4.2.0
// (MIT), with opt-in enabling outside local environments and fail-closed
// download security defaults.

package laravelgraphiql

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-graphiql"
)

const (
	// DefaultRouteURI is the default GraphiQL route path ("/graphiql").
	// PHP equivalent: key in config('graphiql.routes').
	DefaultRouteURI = "/graphiql"
	// DefaultRouteName is the default GraphiQL route name ("graphiql").
	// PHP equivalent: config('graphiql.routes./graphiql.name').
	DefaultRouteName = "graphiql"
	// DefaultViewName is the default namespaced view rendered for GraphiQL
	// routes ("graphiql::index").
	// PHP equivalent: 'graphiql::index'.
	DefaultViewName = "graphiql::index"
	// DefaultDownloadTimeout is the default per-attempt deadline when
	// downloading assets (30s).
	DefaultDownloadTimeout = 30 * time.Second
	// DefaultMaxDownloadBytes is the default per-file byte limit for
	// downloaded assets (5 MiB).
	DefaultMaxDownloadBytes int64 = 5 * 1024 * 1024
)

// DefaultDownloadRetryBackoff returns the default retry backoff delays
// ([1s, 2s, 4s]).
//
// PHP equivalent: DownloadAssetsCommand::handle.
func DefaultDownloadRetryBackoff() []time.Duration {
	return []time.Duration{
		1 * time.Second,
		2 * time.Second,
		4 * time.Second,
	}
}

// RouteGroup selects which Laravel for Go middleware stack wraps a GraphiQL
// route.
type RouteGroup uint8

const (
	// RouteGroupBare registers the route without the web or API middleware
	// stack, matching a bare route with no middleware configured.
	RouteGroupBare RouteGroup = iota
	// RouteGroupWeb registers the route in Laravel's web middleware stack
	// (sessions, cookies, CSRF).
	RouteGroupWeb
	// RouteGroupAPI registers the route in Laravel's API middleware stack.
	RouteGroupAPI
)

// String formats g for diagnostics.
func (g RouteGroup) String() string {
	switch g {
	case RouteGroupBare:
		return "bare"
	case RouteGroupWeb:
		return "web"
	case RouteGroupAPI:
		return "api"
	default:
		return fmt.Sprintf("RouteGroup(%d)", uint8(g))
	}
}

// RouteConfig configures one GraphiQL IDE route.
//
// PHP equivalent: one entry in config('graphiql.routes').
type RouteConfig struct {
	// URI is the route path (default: "/graphiql").
	// PHP equivalent: the array key in config('graphiql.routes').
	URI string
	// Name is the Laravel route name registered via route.Name(...) (default:
	// "graphiql" on [DefaultRouteConfig]). Empty leaves the route unnamed.
	// PHP equivalent: routes.<uri>.name.
	Name string
	// Endpoint is the GraphQL HTTP endpoint URL (default: "/graphql").
	// PHP equivalent: routes.<uri>.endpoint.
	Endpoint string
	// SubscriptionEndpoint is the optional GraphQL subscription endpoint URL.
	// PHP equivalent: routes.<uri>.subscription-endpoint.
	SubscriptionEndpoint string
	// Prefix is an optional route URI prefix (for example "admin" or "/admin").
	// PHP equivalent: routes.<uri>.prefix.
	Prefix string
	// Domain restricts the route to a host pattern (for example
	// "graphql.example.com").
	// PHP equivalent: routes.<uri>.domain.
	Domain string
	// Group selects the Laravel middleware stack (Bare, Web, or API).
	Group RouteGroup
	// Middleware attaches additional Laravel middleware to this route.
	// PHP equivalent: routes.<uri>.middleware.
	Middleware []web.Middleware
	// Title overrides the HTML <title> text (default: "GraphiQL").
	Title string
	// Lang overrides the HTML <html lang="..."> tag (default: "en").
	Lang string
	// Assets optionally overrides [Config.Assets] for this route.
	Assets *graphiql.Assets
	// Headers adds static HTTP headers to GraphiQL.createFetcher({ headers }).
	// Values are redacted in formatting, logging, and JSON output.
	Headers map[string]string
	// CSRF injects the active session's CSRF token into <meta name="csrf-token">
	// and forwards it via CSRFHeaderName. Requires session middleware (such as
	// [RouteGroupWeb]).
	CSRF bool
	// CSRFHeaderName overrides the CSRF header name (default: "X-CSRF-TOKEN").
	CSRFHeaderName string
	// View overrides the rendered view name (default: "graphiql::index").
	View string
}

// DefaultRouteConfig returns the default "/graphiql" route configuration
// pointing to "/graphql" with route name "graphiql".
func DefaultRouteConfig() RouteConfig {
	return RouteConfig{
		URI:            DefaultRouteURI,
		Name:           DefaultRouteName,
		Endpoint:       graphiql.DefaultEndpointURL,
		Title:          graphiql.DefaultTitle,
		Lang:           graphiql.DefaultLang,
		CSRFHeaderName: graphiql.DefaultCSRFHeaderName,
	}
}

// NormalizedPath joins Prefix and URI into a clean leading-slash path without
// a trailing slash (except "/" for the root path).
func (r RouteConfig) NormalizedPath() string {
	return NormalizeRoutePath(r.Prefix, r.URI)
}

// NormalizeRoutePath joins prefix and uri into a normalized leading-slash path
// without a trailing slash (or "/" for root).
func NormalizeRoutePath(prefix, uri string) string {
	cleanPrefix := strings.Trim(strings.TrimSpace(prefix), "/")
	cleanURI := strings.Trim(strings.TrimSpace(uri), "/")
	switch {
	case cleanPrefix == "" && cleanURI == "":
		return "/"
	case cleanPrefix == "":
		return "/" + cleanURI
	case cleanURI == "":
		return "/" + cleanPrefix
	default:
		return "/" + cleanPrefix + "/" + cleanURI
	}
}

// normalizedEndpoint returns Endpoint, defaulting only when the caller used
// DefaultRouteConfig; Validate requires a valid non-empty endpoint.
func (r RouteConfig) effectiveEndpoint() string {
	if r.Endpoint == "" {
		return graphiql.DefaultEndpointURL
	}
	return r.Endpoint
}

func (r RouteConfig) effectiveTitle() string {
	if r.Title == "" {
		return graphiql.DefaultTitle
	}
	return r.Title
}

func (r RouteConfig) effectiveLang() string {
	if r.Lang == "" {
		return graphiql.DefaultLang
	}
	return r.Lang
}

func (r RouteConfig) effectiveCSRFHeaderName() string {
	if r.CSRFHeaderName == "" {
		return graphiql.DefaultCSRFHeaderName
	}
	return r.CSRFHeaderName
}

func (r RouteConfig) effectiveView() string {
	if r.View == "" {
		return DefaultViewName
	}
	return r.View
}

// Validate checks every field of r.
func (r RouteConfig) Validate() error {
	if strings.TrimSpace(r.URI) == "" {
		return fmt.Errorf("%w: route URI must not be empty", ErrInvalidConfig)
	}
	if hasControlOrWhitespace(r.URI) {
		return fmt.Errorf("%w: route URI %q contains whitespace or control characters", ErrInvalidConfig, r.URI)
	}
	if r.Prefix != "" && hasControlOrWhitespace(r.Prefix) {
		return fmt.Errorf("%w: route prefix %q contains whitespace or control characters", ErrInvalidConfig, r.Prefix)
	}
	if r.Domain != "" {
		if hasControlOrWhitespace(r.Domain) || strings.ContainsAny(r.Domain, "/\\?#") {
			return fmt.Errorf("%w: route domain %q is invalid", ErrInvalidConfig, r.Domain)
		}
	}
	if r.Name != "" && hasControlOrWhitespace(r.Name) {
		return fmt.Errorf("%w: route name %q contains whitespace or control characters", ErrInvalidConfig, r.Name)
	}
	if r.Group > RouteGroupAPI {
		return fmt.Errorf("%w: unsupported route group %v", ErrInvalidConfig, r.Group)
	}
	if _, err := graphiql.ParseEndpointURL(r.effectiveEndpoint()); err != nil {
		return fmt.Errorf("%w: route %q endpoint: %w", ErrInvalidConfig, r.NormalizedPath(), err)
	}
	if r.SubscriptionEndpoint != "" {
		if _, err := graphiql.ParseSubscriptionURL(r.SubscriptionEndpoint); err != nil {
			return fmt.Errorf("%w: route %q subscription endpoint: %w", ErrInvalidConfig, r.NormalizedPath(), err)
		}
	}
	if err := graphiql.ValidateLang(r.effectiveLang()); err != nil {
		return fmt.Errorf("%w: route %q lang: %w", ErrInvalidConfig, r.NormalizedPath(), err)
	}
	if r.Assets != nil {
		if err := r.Assets.WithDefaults().Validate(); err != nil {
			return fmt.Errorf("%w: route %q assets: %w", ErrInvalidConfig, r.NormalizedPath(), err)
		}
	}
	if err := graphiql.ValidateHeaderName(r.effectiveCSRFHeaderName()); err != nil {
		return fmt.Errorf("%w: route %q CSRF header name: %w", ErrInvalidConfig, r.NormalizedPath(), err)
	}
	if r.View != "" && hasControlOrWhitespace(r.View) {
		return fmt.Errorf("%w: route %q view name contains whitespace or control characters", ErrInvalidConfig, r.NormalizedPath())
	}
	seenHeaders := make(map[string]string, len(r.Headers))
	for name, value := range r.Headers {
		if err := graphiql.ValidateHeaderName(name); err != nil {
			return fmt.Errorf("%w: route %q header: %w", ErrInvalidConfig, r.NormalizedPath(), err)
		}
		if err := graphiql.ValidateHeaderValue(name, value); err != nil {
			return fmt.Errorf("%w: route %q header: %w", ErrInvalidConfig, r.NormalizedPath(), err)
		}
		lower := strings.ToLower(name)
		if prev, dup := seenHeaders[lower]; dup {
			return fmt.Errorf("%w: route %q has duplicate header names %q and %q", ErrInvalidConfig, r.NormalizedPath(), prev, name)
		}
		seenHeaders[lower] = name
	}
	return nil
}

func (r RouteConfig) clone() RouteConfig {
	cp := r
	cp.Middleware = slices.Clone(r.Middleware)
	cp.Headers = maps.Clone(r.Headers)
	if r.Assets != nil {
		cp.Assets = new(*r.Assets)
	}
	return cp
}

// String redacts static header values and endpoint URL credentials, queries,
// and fragments.
func (r RouteConfig) String() string {
	headerNames := slices.Sorted(maps.Keys(r.Headers))
	return fmt.Sprintf(
		"laravelgraphiql.RouteConfig{URI:%q, Name:%q, Endpoint:%q, SubscriptionEndpoint:%q, Prefix:%q, Domain:%q, Group:%s, Title:%q, Lang:%q, HeaderNames:%v, CSRF:%t, CSRFHeaderName:%q, View:%q}",
		r.URI, r.Name, SanitizeURLForDiagnostics(r.effectiveEndpoint()), SanitizeURLForDiagnostics(r.SubscriptionEndpoint), r.Prefix, r.Domain, r.Group,
		r.effectiveTitle(), r.effectiveLang(), headerNames, r.CSRF, r.effectiveCSRFHeaderName(), r.effectiveView(),
	)
}

// GoString redacts static header values.
func (r RouteConfig) GoString() string { return r.String() }

// Format writes the redacted representation for all fmt verbs.
func (r RouteConfig) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(r.String())) }

// LogValue redacts static header values for slog records.
func (r RouteConfig) LogValue() slog.Value { return slog.StringValue(r.String()) }

// MarshalText redacts static header values.
func (r RouteConfig) MarshalText() ([]byte, error) { return []byte(r.String()), nil }

// MarshalJSON redacts static header values and endpoint URL credentials,
// queries, and fragments.
func (r RouteConfig) MarshalJSON() ([]byte, error) {
	headerNames := slices.Sorted(maps.Keys(r.Headers))
	return json.Marshal(struct {
		URI                  string   `json:"uri"`
		Name                 string   `json:"name,omitempty"`
		Endpoint             string   `json:"endpoint"`
		SubscriptionEndpoint string   `json:"subscription_endpoint,omitempty"`
		Prefix               string   `json:"prefix,omitempty"`
		Domain               string   `json:"domain,omitempty"`
		Group                string   `json:"group"`
		Title                string   `json:"title"`
		Lang                 string   `json:"lang"`
		HeaderNames          []string `json:"header_names,omitempty"`
		CSRF                 bool     `json:"csrf"`
		CSRFHeaderName       string   `json:"csrf_header_name"`
		View                 string   `json:"view"`
	}{
		URI:                  r.URI,
		Name:                 r.Name,
		Endpoint:             SanitizeURLForDiagnostics(r.effectiveEndpoint()),
		SubscriptionEndpoint: SanitizeURLForDiagnostics(r.SubscriptionEndpoint),
		Prefix:               r.Prefix,
		Domain:               r.Domain,
		Group:                r.Group.String(),
		Title:                r.effectiveTitle(),
		Lang:                 r.effectiveLang(),
		HeaderNames:          headerNames,
		CSRF:                 r.CSRF,
		CSRFHeaderName:       r.effectiveCSRFHeaderName(),
		View:                 r.effectiveView(),
	})
}

// Config configures the Laravel for Go GraphiQL package.
//
// [New] populates Config from environment variables (GRAPHIQL_ENABLED,
// GRAPHIQL_SUBSCRIPTION_ENDPOINT, GRAPHIQL_ASSET_URL, ASSET_URL) before invoking caller configure
// callbacks. Zero values for download security fields fail closed: HTTPS is
// required, redirects are refused, and SRI verification is enforced.
//
// PHP equivalent: config/graphiql.php.
type Config struct {
	// Enabled explicitly enables or disables route registration
	// (GRAPHIQL_ENABLED). When nil, routes are enabled only when
	// APP_ENV=local and disabled outside local.
	Enabled *bool
	// Routes lists all GraphiQL routes registered when enabled.
	// PHP equivalent: config('graphiql.routes').
	Routes []RouteConfig
	// Assets configures default script, stylesheet, and favicon URLs and SRI
	// hashes inherited by routes that do not set RouteConfig.Assets.
	Assets graphiql.Assets
	// AssetURL overrides the base origin used for locally downloaded assets
	// (GRAPHIQL_ASSET_URL or ASSET_URL, for example "https://assets.example.com/static").
	AssetURL string
	// RootRelativeLocalAssets emits root-relative "/vendor/graphiql/..." URLs
	// for locally served assets when AssetURL is empty, avoiding reliance on
	// request-derived host headers.
	RootRelativeLocalAssets bool
	// InsecureSkipDownloadIntegrity disables SHA-256/384/512 SRI verification
	// during graphiql:download-assets. Defaults to false (verification on).
	InsecureSkipDownloadIntegrity bool
	// AllowInsecureDownloadHTTP allows http:// asset download URLs (for
	// example against loopback test servers). Defaults to false (HTTPS only).
	AllowInsecureDownloadHTTP bool
	// AllowedDownloadRedirectHosts optionally allowlists hostnames that
	// graphiql:download-assets may follow redirects to (max 5 hops). When
	// empty, all HTTP redirects are refused.
	AllowedDownloadRedirectHosts []string
	// DownloadTimeout sets the per-attempt whole-request deadline (default:
	// 30s when zero).
	DownloadTimeout time.Duration
	// DownloadRetryBackoff sets retry delays after failed attempts. Nil uses
	// [DefaultDownloadRetryBackoff] ([1s, 2s, 4s]); an empty non-nil slice
	// disables retries.
	DownloadRetryBackoff []time.Duration
	// MaxDownloadBytes sets the maximum bytes allowed per downloaded asset
	// (default: 5 MiB when zero).
	MaxDownloadBytes int64
	// DownloadHTTPClient optionally supplies a custom *http.Client (for
	// example with custom TLS roots or a loopback test transport) used by
	// graphiql:download-assets. Redirect policy and per-attempt deadlines are
	// always enforced by this package on a shallow copy of the client.
	DownloadHTTPClient *http.Client
}

// DefaultConfig returns the default GraphiQL configuration:
//   - Enabled is nil (enabled in APP_ENV=local only, opt-in outside local);
//   - Routes contains [DefaultRouteConfig] ("/graphiql" -> "/graphql", name "graphiql");
//   - Assets uses [graphiql.DefaultAssets] (pinned CDN versions with SHA-384 SRI);
//   - DownloadTimeout is 30s, DownloadRetryBackoff is [1s, 2s, 4s], MaxDownloadBytes is 5 MiB.
func DefaultConfig() Config {
	return Config{
		Routes:               []RouteConfig{DefaultRouteConfig()},
		Assets:               graphiql.DefaultAssets(),
		DownloadTimeout:      DefaultDownloadTimeout,
		DownloadRetryBackoff: DefaultDownloadRetryBackoff(),
		MaxDownloadBytes:     DefaultMaxDownloadBytes,
	}
}

func (c *Config) readFrom(env *config.Env) {
	if env == nil {
		return
	}
	if _, ok := env.Lookup("GRAPHIQL_ENABLED"); ok {
		c.Enabled = new(env.Bool("GRAPHIQL_ENABLED", false))
	}
	if sub, ok := env.Lookup("GRAPHIQL_SUBSCRIPTION_ENDPOINT"); ok {
		for i := range c.Routes {
			if c.Routes[i].SubscriptionEndpoint == "" {
				c.Routes[i].SubscriptionEndpoint = sub
			}
		}
	}
	if assetURL, ok := env.Lookup("GRAPHIQL_ASSET_URL"); ok {
		c.AssetURL = assetURL
	} else if assetURL, ok := env.Lookup("ASSET_URL"); ok {
		c.AssetURL = assetURL
	}
}

// IsEnabled reports whether GraphiQL routes should be registered in env.
//
// When [Config.Enabled] is non-nil, its explicit boolean value wins. When nil,
// routes are enabled only in [config.Local] and disabled in production,
// staging, testing, and custom environments.
//
// PHP equivalent: config('graphiql.enabled') / GRAPHIQL_ENABLED.
func (c Config) IsEnabled(env config.Environment) bool {
	if c.Enabled != nil {
		return *c.Enabled
	}
	return env == config.Local
}

// RouteByName looks up a configured route by its [RouteConfig.Name].
func (c Config) RouteByName(name string) (RouteConfig, bool) {
	if name == "" {
		return RouteConfig{}, false
	}
	for _, r := range c.Routes {
		if r.Name == name {
			return r.clone(), true
		}
	}
	return RouteConfig{}, false
}

// RouteForPath looks up a configured route matching path after leading and
// trailing slash normalization.
func (c Config) RouteForPath(path string) (RouteConfig, bool) {
	normalized := NormalizeRoutePath("", path)
	for _, r := range c.Routes {
		if r.NormalizedPath() == normalized {
			return r.clone(), true
		}
	}
	return RouteConfig{}, false
}

func (c Config) effectiveDownloadTimeout() time.Duration {
	if c.DownloadTimeout == 0 {
		return DefaultDownloadTimeout
	}
	return c.DownloadTimeout
}

func (c Config) effectiveMaxDownloadBytes() int64 {
	if c.MaxDownloadBytes == 0 {
		return DefaultMaxDownloadBytes
	}
	return c.MaxDownloadBytes
}

func (c Config) effectiveRetryBackoff() []time.Duration {
	if c.DownloadRetryBackoff == nil {
		return DefaultDownloadRetryBackoff()
	}
	return c.DownloadRetryBackoff
}

// Validate checks every field of c, including all routes, assets, asset URL,
// and download controls.
func (c Config) Validate() error {
	if err := c.Assets.WithDefaults().Validate(); err != nil {
		return fmt.Errorf("%w: assets: %w", ErrInvalidConfig, err)
	}
	if c.AssetURL != "" {
		if err := validateAssetBaseURL(c.AssetURL); err != nil {
			return fmt.Errorf("%w: ASSET_URL: %w", ErrInvalidConfig, err)
		}
	}
	if c.DownloadTimeout < 0 {
		return fmt.Errorf("%w: DownloadTimeout must not be negative", ErrInvalidConfig)
	}
	if c.MaxDownloadBytes < 0 {
		return fmt.Errorf("%w: MaxDownloadBytes must not be negative", ErrInvalidConfig)
	}
	for i, delay := range c.DownloadRetryBackoff {
		if delay < 0 {
			return fmt.Errorf("%w: DownloadRetryBackoff[%d] must not be negative", ErrInvalidConfig, i)
		}
	}
	for i, host := range c.AllowedDownloadRedirectHosts {
		if host == "" || hasControlOrWhitespace(host) || strings.ContainsAny(host, "/\\:@?#") {
			return fmt.Errorf("%w: AllowedDownloadRedirectHosts[%d] (%q) must be a bare hostname", ErrInvalidConfig, i, host)
		}
	}

	type routeKey struct {
		group  RouteGroup
		domain string
		path   string
	}
	seenPaths := make(map[routeKey]struct{}, len(c.Routes))
	seenNames := make(map[string]struct{}, len(c.Routes))
	for _, r := range c.Routes {
		if err := r.Validate(); err != nil {
			return err
		}
		key := routeKey{
			group:  r.Group,
			domain: strings.ToLower(r.Domain),
			path:   r.NormalizedPath(),
		}
		if _, dup := seenPaths[key]; dup {
			return fmt.Errorf("%w: duplicate route path %q (domain %q, group %s)", ErrInvalidConfig, key.path, r.Domain, r.Group)
		}
		seenPaths[key] = struct{}{}
		if r.Name != "" {
			if _, dup := seenNames[r.Name]; dup {
				return fmt.Errorf("%w: duplicate route name %q", ErrInvalidConfig, r.Name)
			}
			seenNames[r.Name] = struct{}{}
		}
	}
	return nil
}

func (c Config) clone() Config {
	cp := c
	if c.Enabled != nil {
		cp.Enabled = new(*c.Enabled)
	}
	if c.Routes != nil {
		cp.Routes = make([]RouteConfig, len(c.Routes))
		for i, r := range c.Routes {
			cp.Routes[i] = r.clone()
		}
	}
	cp.AllowedDownloadRedirectHosts = slices.Clone(c.AllowedDownloadRedirectHosts)
	if c.DownloadRetryBackoff != nil {
		cp.DownloadRetryBackoff = slices.Clone(c.DownloadRetryBackoff)
	}
	return cp
}

// String redacts route header values and diagnostic URL query parameters.
func (c Config) String() string {
	enabled := "local-only"
	if c.Enabled != nil {
		enabled = fmt.Sprintf("%t", *c.Enabled)
	}
	return fmt.Sprintf(
		"laravelgraphiql.Config{Enabled:%s, Routes:%d, AssetURL:%q, RootRelativeLocalAssets:%t, InsecureSkipDownloadIntegrity:%t, AllowInsecureDownloadHTTP:%t, DownloadTimeout:%s, MaxDownloadBytes:%d}",
		enabled, len(c.Routes), SanitizeURLForDiagnostics(c.AssetURL), c.RootRelativeLocalAssets,
		c.InsecureSkipDownloadIntegrity, c.AllowInsecureDownloadHTTP, c.effectiveDownloadTimeout(), c.effectiveMaxDownloadBytes(),
	)
}

// GoString returns the redacted representation.
func (c Config) GoString() string { return c.String() }

// Format writes the redacted representation for all fmt verbs.
func (c Config) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(c.String())) }

// LogValue returns the redacted representation for slog records.
func (c Config) LogValue() slog.Value { return slog.StringValue(c.String()) }

// MarshalText returns the redacted representation.
func (c Config) MarshalText() ([]byte, error) { return []byte(c.String()), nil }

// MarshalJSON encodes Config with sensitive header values and URL query tokens
// redacted.
func (c Config) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Enabled                       *bool         `json:"enabled"`
		Routes                        []RouteConfig `json:"routes"`
		AssetURL                      string        `json:"asset_url,omitempty"`
		RootRelativeLocalAssets       bool          `json:"root_relative_local_assets"`
		InsecureSkipDownloadIntegrity bool          `json:"insecure_skip_download_integrity"`
		AllowInsecureDownloadHTTP     bool          `json:"allow_insecure_download_http"`
		AllowedDownloadRedirectHosts  []string      `json:"allowed_download_redirect_hosts,omitempty"`
		DownloadTimeout               time.Duration `json:"download_timeout"`
		MaxDownloadBytes              int64         `json:"max_download_bytes"`
	}{
		Enabled:                       c.Enabled,
		Routes:                        c.Routes,
		AssetURL:                      SanitizeURLForDiagnostics(c.AssetURL),
		RootRelativeLocalAssets:       c.RootRelativeLocalAssets,
		InsecureSkipDownloadIntegrity: c.InsecureSkipDownloadIntegrity,
		AllowInsecureDownloadHTTP:     c.AllowInsecureDownloadHTTP,
		AllowedDownloadRedirectHosts:  slices.Clone(c.AllowedDownloadRedirectHosts),
		DownloadTimeout:               c.effectiveDownloadTimeout(),
		MaxDownloadBytes:              c.effectiveMaxDownloadBytes(),
	})
}

func hasControlOrWhitespace(s string) bool {
	for i := range len(s) {
		b := s[i]
		if b <= 0x20 || b == 0x7f {
			return true
		}
	}
	return false
}
