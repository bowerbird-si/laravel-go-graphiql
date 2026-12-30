# Configuration

Configure `laravelgraphiql` through environment variables and `Config` / `RouteConfig` callbacks passed to `laravelgraphiql.New`.

## Environment variables

`laravelgraphiql.New` reads these variables from `app.Env()` before running any configure callbacks passed in code:

| Variable | Default | Effect |
| --- | --- | --- |
| `GRAPHIQL_ENABLED` | Unset (local only) | `true` enables route registration in every environment; `false` disables it everywhere. When unset, routes register only when `APP_ENV=local`. Invalid values stop application boot via `config.Env.Err()`. |
| `GRAPHIQL_SUBSCRIPTION_ENDPOINT` | Unset (`""`) | Populates `SubscriptionEndpoint` on the default `/graphiql` route before any `configure` callback runs (must be a root-relative path or `ws://`, `wss://`, `http://`, `https://` URL). When replacing `cfg.Routes` in code, set `SubscriptionEndpoint` explicitly on each custom `RouteConfig`. |
| `GRAPHIQL_ASSET_URL` | Inherits `ASSET_URL` | Sets the base URL for local GraphiQL files only. An explicit empty string clears the inherited base. |
| `ASSET_URL` | Unset (`""`) | Base URL (without userinfo, query parameters, or fragments) prepended to local asset paths under `public/vendor/graphiql/` (for example `https://assets.example.com/static`). |

Laravel for Go 0.7 uses `ASSET_URL` for built Vite assets. If both sets of files share a host, keep your current `ASSET_URL`. To separate them, set both variables.

```dotenv
ASSET_URL=https://vite.example.com
GRAPHIQL_ASSET_URL=https://ide.example.com/static
```

With this configuration, GraphiQL requests local files under `https://ide.example.com/static/vendor/graphiql/`. To use the page origin instead, set `GRAPHIQL_ASSET_URL=` and `cfg.RootRelativeLocalAssets = true`. The configure callback runs last. These settings leave the default CDN links unchanged.

## `Config` reference

Configure `Config` inside `laravelgraphiql.New(func(cfg *laravelgraphiql.Config) { ... })`:

| Field | Default | Description |
| --- | --- | --- |
| `Enabled` (`*bool`) | `nil` | Explicit override for route registration. `nil` enables routes only when `APP_ENV=local`. Set with `new(true)` or `new(false)`. |
| `Routes` (`[]RouteConfig`) | `[DefaultRouteConfig()]` | Routes registered when enabled. Duplicate `(Group, Domain, NormalizedPath)` entries or duplicate non-empty route names fail boot with `ErrInvalidConfig`. |
| `Assets` (`graphiql.Assets`) | `graphiql.DefaultAssets()` | Default CDN URLs and SHA-384 SRI digests inherited by routes that leave `RouteConfig.Assets` nil. |
| `AssetURL` (`string`) | `""` | Overrides the base URL used for local asset files (must not contain userinfo, query parameters, or fragments). |
| `RootRelativeLocalAssets` (`bool`) | `false` | Emits root-relative `/vendor/graphiql/...` URLs for local files when `AssetURL` is empty. Set to `true` when `Config.AssetURL` is empty behind untrusted proxies. |
| `InsecureSkipDownloadIntegrity` (`bool`) | `false` | Disables SRI verification in `graphiql:download-assets`. Keep `false` unless mirroring unpinned local fixtures. |
| `AllowInsecureDownloadHTTP` (`bool`) | `false` | Permits `http://` asset URLs during `graphiql:download-assets`. Keep `false` in production. |
| `AllowedDownloadRedirectHosts` (`[]string`) | `nil` | Bare hostnames permitted as redirect targets during `graphiql:download-assets` (capped at 5 hops). Empty refuses all redirects. |
| `DownloadTimeout` (`time.Duration`) | `30s` | Per-attempt whole-request deadline (connect, redirects, headers, and full body transfer). |
| `DownloadRetryBackoff` (`[]time.Duration`) | `[1s, 2s, 4s]` | Retry delays after failed download attempts. Set `[]time.Duration{}` to disable retries. |
| `MaxDownloadBytes` (`int64`) | `5 MiB` | Maximum response body size per downloaded asset. |
| `DownloadHTTPClient` (`*http.Client`) | `nil` | Optional client whose transport is used by `graphiql:download-assets`. Redirect policy and per-attempt deadlines are always enforced on a shallow copy. |

## `RouteConfig` reference

Each entry in `Config.Routes` configures one `GET` (and `HEAD`) route:

| Field | Default | Description |
| --- | --- | --- |
| `URI` (`string`) | `"/graphiql"` | Route path. Leading and trailing slashes are normalized (`"/"` stays `"/"`). |
| `Name` (`string`) | `"graphiql"` (on default route) | Registered Laravel route name for `urls.Route(ctx, name)`. Empty leaves the route unnamed. |
| `Endpoint` (`string`) | `"/graphql"` | GraphQL HTTP endpoint URL. Validated with `graphiql.ParseEndpointURL`. |
| `SubscriptionEndpoint` (`string`) | `""` | Optional subscription endpoint URL. Validated with `graphiql.ParseSubscriptionURL`. |
| `Prefix` (`string`) | `""` | Optional route URI prefix (for example `"admin"` mounts `"/graphiql"` at `"/admin/graphiql"`). |
| `Domain` (`string`) | `""` | Optional host pattern restricting which `Host` headers match this route. |
| `Group` (`RouteGroup`) | `RouteGroupBare` | Middleware stack: `RouteGroupBare` (no stack), `RouteGroupWeb` (sessions, cookies, CSRF), or `RouteGroupAPI`. |
| `Middleware` (`[]web.Middleware`) | `nil` | Additional Laravel middleware attached to the route. |
| `Title` (`string`) | `"GraphiQL"` | HTML `<title>` text. |
| `Lang` (`string`) | `"en"` | Validated `<html lang="...">` tag. |
| `Assets` (`*graphiql.Assets`) | `nil` | Per-route asset override. When nil, inherits `Config.Assets`. |
| `Headers` (`map[string]string`) | `nil` | Static HTTP headers passed to `GraphiQL.createFetcher({ headers })`. Values are redacted in formatting, logs, and JSON. |
| `CSRF` (`bool`) | `false` | Renders `<meta name="csrf-token">` from the active session and sends `CSRFHeaderName` on GraphQL requests. Requires session middleware (for example `RouteGroupWeb`); otherwise returns HTTP 500. |
| `CSRFHeaderName` (`string`) | `"X-CSRF-TOKEN"` | Header name used when `CSRF` is `true`. Supersedes any static header with the same name (ASCII case-insensitive). |
| `View` (`string`) | `"graphiql::index"` | View name rendered by `web.View`. |

## Startup validation and service lookup

`Package.Register` calls `cfg.Validate()` during `laravel.New`, failing fast with `ErrInvalidConfig` on malformed URLs, invalid language tags or header tokens, negative download limits, malformed redirect hostnames, or duplicate route paths and names.

Inspect the resolved configuration from any request, job, or command context with `laravelgraphiql.From(ctx)`:

```go
svc := laravelgraphiql.From(ctx)
if svc.Enabled() {
	if rc, ok := svc.RouteByName("graphiql"); ok {
		_ = rc.NormalizedPath()
	}
}
```
