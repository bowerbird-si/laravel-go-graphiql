# Migrating from PHP

Map `mll-lab/laravel-graphiql` v4.2.0 configuration keys, asset helpers, routes, views, and commands to `laravel-go-graphiql`.

## Quick comparison

Before (`config/graphiql.php` in PHP):

```php
return [
    'routes' => [
        '/graphiql' => [
            'name' => 'graphiql',
            'middleware' => ['web'],
            'endpoint' => '/graphql',
            'subscription-endpoint' => env('GRAPHIQL_SUBSCRIPTION_ENDPOINT', null),
        ],
    ],
    'enabled' => env('GRAPHIQL_ENABLED', true),
];
```

After (`bootstrap/app.go` in Laravel for Go):

```go
laravel.Options{
	Packages: []laravel.Package{
		laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
			cfg.Routes = []laravelgraphiql.RouteConfig{
				{
					URI:      "/graphiql",
					Name:     "graphiql",
					Endpoint: "/graphql",
					Group:    laravelgraphiql.RouteGroupWeb,
					CSRF:     true,
				},
			}
		}),
	},
}
```

## Mapping table

| PHP (`mll-lab/laravel-graphiql` v4.2.0) | Go (`laravel-go-graphiql`) |
| --- | --- |
| `GraphiQLServiceProvider` | `laravelgraphiql.New(...)` in `laravel.Options.Packages` |
| `config('graphiql.enabled')` / `GRAPHIQL_ENABLED` | `Config.Enabled` (`*bool`) / `GRAPHIQL_ENABLED` (opt-in outside `local` when unset) |
| `config('graphiql.routes')` | `Config.Routes` (`[]laravelgraphiql.RouteConfig`) |
| `routes.<uri>.name` | `RouteConfig.Name` (registered with `route.Name(...)`, usable via `urls.Route`) |
| `routes.<uri>.endpoint` | `RouteConfig.Endpoint` / `graphiql.WithEndpoint` |
| `routes.<uri>.subscription-endpoint` / `GRAPHIQL_SUBSCRIPTION_ENDPOINT` | `RouteConfig.SubscriptionEndpoint` / `GRAPHIQL_SUBSCRIPTION_ENDPOINT` |
| `routes.<uri>.middleware` (`['web']`, custom) | `RouteConfig.Group` (`RouteGroupBare`, `RouteGroupWeb`, `RouteGroupAPI`) + `RouteConfig.Middleware` |
| `routes.<uri>.prefix` | `RouteConfig.Prefix` |
| `routes.<uri>.domain` | `RouteConfig.Domain` |
| `GraphiQLController::maybeURL($endpoint)` | `graphiql.ParseEndpointURL`, `graphiql.ParseSubscriptionURL`, `graphiql.ParseAssetURL` |
| `GraphiQLAsset::*_LOCAL_PATH` | `graphiql.ReactJSLocalPath`, `ReactDOMJSLocalPath`, `GraphiQLCSSLocalPath`, `PluginExplorerCSSLocalPath`, `FaviconLocalPath`, `GraphiQLJSLocalPath`, `PluginExplorerJSLocalPath` |
| `GraphiQLAsset::*_SOURCE_URL` | `graphiql.ReactJSCDNURL`, `ReactDOMJSCDNURL`, `GraphiQLCSSCDNURL`, `PluginExplorerCSSCDNURL`, `FaviconCDNURL`, `GraphiQLJSCDNURL`, `PluginExplorerJSCDNURL` |
| `GraphiQLAsset::availableURL()` / asset accessors | `laravelgraphiql.AvailableAssets`, `AvailableAssetsForConfig`, `Assets.ResolveLocal` |
| `GraphiQLAsset::publicPath($path)` | `laravelgraphiql.PublicPath(basePath, relativePath)` |
| `GraphiQLAsset::localURL($path)` | `laravelgraphiql.LocalURL`, `LocalURLForConfig`, `LocalURLWithOrigin` |
| `php artisan graphiql:download-assets` | `go run . graphiql:download-assets` / `laravelgraphiql.DownloadAssets` |
| `php artisan vendor:publish --tag=graphiql-view` | `go run . vendor:publish graphiql` (writes `resources/views/vendor/graphiql/index.html`) |
| `resources/views/vendor/graphiql/index.blade.php` | `resources/views/vendor/graphiql/index.html` (passed `graphiql.TemplateData`) |

## Deliberate differences

Every difference recorded as `diverged` in [`parity.toml`](../parity.toml):

1. **Opt-in outside `local` (`config.enabled`):** When `GRAPHIQL_ENABLED` is unset, this package registers routes only when `APP_ENV=local` and leaves them unregistered in `production`, `staging`, `testing`, and custom environments. Set `GRAPHIQL_ENABLED=true` or `cfg.Enabled = new(true)` and attach authentication middleware if you enable GraphiQL outside `local`.
2. **Pinned CDN versions with SHA-384 SRI (`asset.cdn-defaults`):** Default CDN assets pin exact package versions (`react@18.3.1`, `react-dom@18.3.1`, `graphiql@4.1.2`, `@graphiql/plugin-explorer@4.0.6`, and a commit-pinned favicon) with verified `sha384` Subresource Integrity digests; scripts and stylesheets emit `integrity` and `crossorigin="anonymous"`, and the favicon digest is verified during downloads.
3. **Validated default endpoint (`config.route.endpoint`):** Every route defaults its endpoint to `/graphql` when omitted, and every configured endpoint URL is validated as a non-empty root-relative path or absolute `http://`/`https://` URL.
4. **Strict URL validation (`controller.maybe-url`):** Every configured endpoint, subscription, and asset URL is validated: root-relative paths (excluding `//` and `/\`) and absolute `http(s)` URLs (`ws(s)` and `http(s)` for subscriptions) are accepted, while unsafe schemes (such as `javascript:`, `data:`, and `vbscript:`), invalid UTF-8, and ASCII control bytes are rejected.
5. **Context-aware HTML and JavaScript escaping with CSP nonces (`view.escaping`):** All HTML text, attributes, and `<script>` values are escaped through Go's context-aware `html/template`, and `vite.CSPNonce(r)` (or `PageOptions.CSPNonce`) is emitted on `<style>`, stylesheet `<link>`, and `<script>` tags.
6. **Bound prefixed routes (`route.prefix`):** Each route binds its `RouteConfig` directly to its handler at registration time, so prefixed routes register under `/<prefix>/<uri>` and respond with `200 OK`.
7. **View publishing without a PHP config file (`provider.publish`):** `vendor:publish graphiql` publishes `resources/views/vendor/graphiql/index.html`; configuration uses Go structs and environment variables instead of a published config file.
8. **No Lumen compatibility layer (`provider.lumen`):** Use `laravelgraphiql` for Laravel for Go 0.3 or the stdlib-only `graphiql` package for standalone Go servers.
