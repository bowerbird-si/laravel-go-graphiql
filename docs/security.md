# Security

Review the trust boundaries, validation rules, escaping guarantees, and download controls enforced by `laravel-go-graphiql`, alongside the controls your application must still provide.

To report a vulnerability privately, follow [SECURITY.md](../SECURITY.md). For the full threat analysis and fuzz target inventory, see the [threat model](../design/threat-model.md).

## What this package enforces

- **Opt-in outside `local`:** When `GRAPHIQL_ENABLED` is unset, `laravelgraphiql` enables routes only in `APP_ENV=local` and leaves routes unregistered in `production`, `staging`, `testing`, and custom environments.
- **Validated URLs:** `EndpointURL`, `SubscriptionURL`, and `AssetURL` accept only root-relative paths (excluding protocol-relative `//` and `/\`) and explicit `http://` or `https://` URLs (`ws://`, `wss://`, `http://`, `https://` for subscriptions). Unsafe schemes (such as `javascript:`, `data:`, `vbscript:`), invalid UTF-8, surrounding whitespace, backslashes in authorities, and ASCII control bytes are rejected.
- **Context-aware escaping:** HTML text, attributes, and JavaScript values inside `<script>` are rendered through Go's `html/template`. Validated `nonce`, `integrity`, and `crossorigin` attributes are emitted via re-validated `template.HTMLAttr` helpers (`NonceAttr`, `IntegrityAttr`, `CrossOriginAttr`).
- **Pinned CDN assets with SRI:** Default CDN URLs pin exact versions of React 18, ReactDOM 18, GraphiQL 4, Plugin Explorer 4, and the GraphQL favicon with verified `sha384` Subresource Integrity digests. Scripts and stylesheets emit `integrity` and `crossorigin="anonymous"`; the favicon digest is verified during `graphiql:download-assets`.
- **Content Security Policy nonces:** `laravelgraphiql` propagates `vite.CSPNonce(r)` (validated as `[A-Za-z0-9+/=_-]`, `<= 512` bytes) onto inline `<style>`, external `<link rel="stylesheet">`, external `<script>`, and inline `<script>` elements.
- **No-store cache control on IDE responses:** Every GraphiQL IDE response sets `Cache-Control: private, no-store` so shared caches do not store or reuse pages carrying nonces, CSRF tokens, static headers, or signed endpoint URLs.
- **Secret and URL diagnostic redaction:** `CSPNonce`, `PageOptions`, `TemplateData`, `HeaderEntry`, `RouteConfig`, and `Config` redact nonces, CSRF tokens, header values, and URL userinfo, queries, and fragments across `String`, `GoString`, `Format`, `LogValue`, `MarshalText`, and `MarshalJSON`. Validation and redirect errors return fixed reasons without echoing raw URLs, and download HTTP errors report status codes without remote response bodies.
- **Download controls (`graphiql:download-assets`):**
  - Preflights all seven URLs and SRI digests before sending any network request.
  - Enforces HTTPS unless `AllowInsecureDownloadHTTP` is enabled (and restricts downloads to `http`/`https` even when enabled).
  - Disables cookie jars on the download client and refuses all HTTP redirects unless the target hostname is explicitly listed in `AllowedDownloadRedirectHosts` (at most 5 hops, stripping `Referer`, `Authorization`, `Proxy-Authorization`, `Cookie`, and redirect URL userinfo).
  - Applies a per-attempt whole-request `context.WithTimeout` deadline (`30s` default) and a per-file response size cap (`5 MiB` default).
  - Verifies SRI digests in constant time (`crypto/subtle.ConstantTimeCompare`) before touching disk.
  - Uses `os.OpenRoot` with per-segment `Lstat` + `OpenRoot` + `os.SameFile` checks to block symlink traversal, writing to exclusive temporary files (`O_CREATE|O_EXCL`) before atomic rename.

## What your application must still enforce

- **Authentication and authorization:** `RouteGroupWeb` enables sessions and CSRF protection, not authentication or authorization. Whenever you enable GraphiQL outside `local`, attach explicit authentication (`auth.Authenticate{}`) and authorization middleware in `RouteConfig.Middleware`.
- **Static fetcher headers are visible to IDE visitors:** Any static `RouteConfig.Headers` configured on a route are embedded in the rendered HTML page so the browser can send them to the GraphQL endpoint. Every visitor permitted to open the route can read those header values; prefer session cookies with `CSRF: true` over shared static credentials.
- **Content Security Policy header:** Configure middleware that generates a fresh cryptographic nonce per request, stores it with `vite.WithCSPNonce(r.Context(), nonce)`, and emits a strict `Content-Security-Policy` response header.
- **Local asset origin and directory permissions:** Local files served from `public/vendor/graphiql/` execute on the application's origin without cross-origin SRI attributes. Keep `public/vendor/graphiql/` read-only to the web server process in production, and configure a fixed `GRAPHIQL_ASSET_URL` or set `Config.RootRelativeLocalAssets = true` when `Config.AssetURL` is empty behind untrusted proxies. Root-relative URLs use the page's origin and avoid deriving an asset host from request headers.
- **GraphQL endpoint authorization and introspection policy:** GraphiQL is a client UI; enforce schema authorization, query depth/complexity limits, and introspection policy on your GraphQL server.
