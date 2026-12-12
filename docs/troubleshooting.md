# Troubleshooting

Diagnose common setup, routing, CSRF, asset download, and build errors when using `laravel-go-graphiql`.

## `GET /graphiql` returns `404 Not Found`

- **Cause:** `APP_ENV` is not `local` (for example `testing`, `staging`, or `production`) and `GRAPHIQL_ENABLED` is unset, or `GRAPHIQL_ENABLED=false`.
- **Fix:** For local development set `APP_ENV=local`. In tests or protected non-local environments, opt in explicitly with `GRAPHIQL_ENABLED=true` or `cfg.Enabled = new(true)` and attach authentication middleware in non-local environments.

## `GET /graphiql` returns `500 Internal Server Error` with CSRF enabled

- **Cause:** `RouteConfig.CSRF` is `true`, but the route uses `RouteGroupBare` (the default) without session middleware, so `r.HasSession()` is false.
- **Fix:** Set `Group: laravelgraphiql.RouteGroupWeb` on the `RouteConfig` (or attach session middleware via `RouteConfig.Middleware`).

## `laravel.New` fails with `ErrInvalidConfig`

- **Cause:** One of the following failed startup validation:
  - Duplicate route names or duplicate `(Group, Domain, NormalizedPath)` entries.
  - An invalid `Endpoint`, `SubscriptionEndpoint`, `AssetURL`, `Lang`, `Headers` entry, or `AllowedDownloadRedirectHosts` entry.
  - An invalid boolean value in `GRAPHIQL_ENABLED` (reported by `config.Env.Err()`).
- **Fix:** Check the wrapped sentinel error (`graphiql.ErrInvalidEndpointURL`, `graphiql.ErrInvalidSubscriptionURL`, `graphiql.ErrInvalidAssetURL`, `graphiql.ErrInvalidLang`, `graphiql.ErrInvalidHeaderName`, `graphiql.ErrInvalidHeaderValue`, or `laravelgraphiql.ErrInvalidConfig`) and correct the offending field or environment variable.

## `graphiql:download-assets` fails before sending any HTTP request

- **Cause (`ErrMissingIntegrityHash`):** One of the seven configured assets has no `SRIHash` while integrity verification is enabled (`InsecureSkipDownloadIntegrity` is `false`).
- **Fix:** Compute and set a SHA-256, SHA-384, or SHA-512 SRI hash for each custom mirror asset with `graphiql.ComputeSRIHash` or `graphiql.ParseSRIHash`.
- **Cause (`ErrInsecureDownloadURL`):** An asset URL uses a relative path or `http://` while `AllowInsecureDownloadHTTP` is `false`.
- **Fix:** Use `https://` mirror URLs, or set `AllowInsecureDownloadHTTP: true` only for isolated local test servers.

## `graphiql:download-assets` fails with `ErrRedirectBlocked`

- **Cause:** The asset host responded with an HTTP redirect and `AllowedDownloadRedirectHosts` is empty, does not include the target hostname, or the redirect chain exceeded 5 hops.
- **Fix:** Point the asset URL at the final CDN URL directly, or explicitly add the trusted redirect hostname to `Config.AllowedDownloadRedirectHosts`.

## `graphiql:download-assets` fails with `ErrDownloadTooLarge` or `ErrIntegrityMismatch`

- **Cause:** The remote response exceeded `Config.MaxDownloadBytes` (default 5 MiB) or its SHA-256/384/512 digest did not match the configured `SRIHash`.
- **Fix:** Verify the mirror serves the exact pinned asset version. If using a larger custom bundle, raise `Config.MaxDownloadBytes` and update its `SRIHash`.

## `graphiql:download-assets` or local asset checks ignore files (`ErrSymlinkViolation`)

- **Cause:** `public/`, `public/vendor/`, `public/vendor/graphiql/`, or an asset file inside it is a symbolic link.
- **Fix:** Use real directories and regular files under `<APP_BASE_PATH>/public/vendor/graphiql/`.

## Custom `vendor/graphiql/index.html` is not picked up

- **Cause:** `laravel.Options.Views` does not include `vendor/graphiql/index.html`, or `RouteConfig.View` points to another view name.
- **Fix:** Run `go run . vendor:publish graphiql` and ensure your application's `Options.Views` embeds or serves `resources/views`.

## Building for 32-bit (`GOARCH=386`) fails on `laravelgraphiql`

- **Cause:** `go.laravel.com@v0.3.0/pagination` has an integer overflow on 32-bit targets.
- **Fix:** Import the root stdlib-only `graphiql` package for 32-bit binaries; it has zero external dependencies and passes `GOARCH=386` tests cleanly.
