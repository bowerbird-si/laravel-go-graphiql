# Assets and views

Serve pinned CDN assets with SHA-384 Subresource Integrity hashes, download them locally with `graphiql:download-assets`, or customize the `graphiql::index` view template.

## Pinned CDN defaults

By default, `graphiql.DefaultAssets()` serves all seven GraphiQL 4 assets from exact pinned CDN versions with verified `sha384` SRI digests and `crossorigin="anonymous"` on `<script>` and `<link rel="stylesheet">` tags:

| Asset | Local path beneath `public/` | Pinned version |
| --- | --- | --- |
| React UMD | `vendor/graphiql/react.production.min.js` | `react@18.3.1` |
| ReactDOM UMD | `vendor/graphiql/react-dom.production.min.js` | `react-dom@18.3.1` |
| GraphiQL CSS | `vendor/graphiql/graphiql.css` | `graphiql@4.1.2` |
| Plugin Explorer CSS | `vendor/graphiql/graphiql-plugin-explorer.css` | `@graphiql/plugin-explorer@4.0.6` |
| GraphiQL UMD | `vendor/graphiql/graphiql.js` | `graphiql@4.1.2` |
| Plugin Explorer UMD | `vendor/graphiql/graphiql-plugin-explorer.js` | `@graphiql/plugin-explorer@4.0.6` |
| Favicon | `vendor/graphiql/favicon.ico` | Commit-pinned GraphQL favicon |

`<link rel="shortcut icon">` omits HTML `integrity` and `crossorigin` attributes, while its SHA-384 digest is verified whenever `graphiql:download-assets` fetches it.

## Downloading assets locally

Run the `graphiql:download-assets` console command to fetch all seven assets into `public/vendor/graphiql/`:

```shellscript
go run . graphiql:download-assets
```

Before sending any HTTP request, the command preflights all seven configured asset URLs and SRI digests. For each file, it:

1. Enforces HTTPS (unless `Config.AllowInsecureDownloadHTTP` is `true`).
2. Refuses HTTP redirects unless the target host is listed in `Config.AllowedDownloadRedirectHosts` (at most 5 hops).
3. Applies a whole-attempt deadline (`Config.DownloadTimeout`, default `30s`) with bounded retry backoff (`[1s, 2s, 4s]`).
4. Caps response bodies at `Config.MaxDownloadBytes` (default 5 MiB).
5. Verifies the SHA-256, SHA-384, or SHA-512 SRI digest in constant time (unless `Config.InsecureSkipDownloadIntegrity` is `true`).
6. Writes to an exclusive temporary file inside symlink-checked `os.Root` handles and renames atomically into place.

## Local asset override resolution

At request time, `AvailableAssetsForConfig` checks each asset beneath `<APP_BASE_PATH>/public/vendor/graphiql/` using `os.Root` and `Lstat`:

- If a regular, non-symlink file exists at `public/vendor/graphiql/<file>`, the rendered page loads that local URL (omitting cross-origin CDN SRI attributes).
- Partial local sets are supported: any missing file falls back to its pinned CDN URL with SRI.
- Symlinks beneath `public/` are ignored and fall back to the CDN URL.

Local asset URLs resolve in this precedence order:

1. `Config.AssetURL` (`GRAPHIQL_ASSET_URL`, falling back to `ASSET_URL`), for example `https://assets.example.com/static/vendor/graphiql/graphiql.js`.
2. Root-relative `/vendor/graphiql/<file>` when `Config.RootRelativeLocalAssets` is `true`.
3. Laravel's `urls.To(ctx, relativePath)` (request host during an HTTP request, `APP_URL` outside a request).

`RootRelativeLocalAssets` defaults to `false`. If `Config.AssetURL` is empty and the app runs behind proxies you do not trust to control the request host, set `cfg.RootRelativeLocalAssets = true` in the option function passed to `laravelgraphiql.New`. The browser then loads local assets from the page's origin without deriving the asset URL from request host headers.

## Customizing the `graphiql::index` view

`laravelgraphiql` registers its built-in `html/template` under the `"graphiql"` view namespace as `graphiql::index`. To publish a copy you can edit:

```shellscript
go run . vendor:publish graphiql
```

This writes `resources/views/vendor/graphiql/index.html`. Whenever your application embeds `resources/views` in `laravel.Options.Views`, Laravel for Go renders your `vendor/graphiql/index.html` override in place of the package default.

You can also assign a different view per route via `RouteConfig.View`. Every view receives a `graphiql.TemplateData` value containing:

- `URL`, `SubscriptionURL`: validated endpoint strings.
- `Title`, `Lang`: HTML title and language tag.
- `CSPNonce`, `NonceAttr`: per-request nonce string and validated `nonce="..."` `template.HTMLAttr` helper.
- `Assets`: `ReactJS`, `ReactDOMJS`, `GraphiQLCSS`, `PluginExplorerCSS`, `Favicon`, `GraphiQLJS`, `PluginExplorerJS` (each with `URL`, `Integrity`, `CrossOrigin`, `IntegrityAttr`, and `CrossOriginAttr`).
- `StaticHeaders`, `CSRFToken`, `CSRFHeaderName`, `HasHeaders`: fetcher header configuration.
