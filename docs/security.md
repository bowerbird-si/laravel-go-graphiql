# Security

Review the trust boundaries, validation rules, escaping guarantees, and download controls enforced by `laravel-go-graphiql`, alongside the controls your application must still provide.

To report a vulnerability privately, follow [SECURITY.md](../SECURITY.md). For the full threat analysis and fuzz target inventory, see the [threat model](../design/threat-model.md).

## What this package enforces

- **Opt-in outside `local`:** When `GRAPHIQL_ENABLED` is unset, `laravelgraphiql` enables routes only in `APP_ENV=local` and leaves routes unregistered in `production`, `staging`, `testing`, and custom environments.
- **Validated URLs:** `EndpointURL`, `SubscriptionURL`, and `AssetURL` accept only root-relative paths (excluding protocol-relative `//` and `/\`) and explicit `http://` or `https://` URLs (`ws://`, `wss://`, `http://`, `https://` for subscriptions). Unsafe schemes (such as `javascript:`, `data:`, `vbscript:`), invalid UTF-8, surrounding whitespace, backslashes in authorities, and ASCII control bytes are rejected.
- **Context-aware escaping:** HTML text, attributes, and JavaScript values inside `<script>` are rendered through Go's `html/template`. Validated `nonce`, `integrity`, and `crossorigin` attributes are emitted via re-validated `template.HTMLAttr` helpers (`NonceAttr`, `IntegrityAttr`, `CrossOriginAttr`).
- **Pinned CDN assets with SRI:** Default CDN URLs pin exact versions of React 18, ReactDOM 18, GraphiQL 4, Plugin Explorer 4, and the GraphQL favicon with verified `sha384` Subresource Integrity digests and `crossorigin="anonymous"`.
- **Content Security Policy nonces:** `laravelgraphiql` propagates `vite.CSPNonce(r)` (validated as `[A-Za-z0-9+/=_-]`, `<= 512` bytes) onto inline `<style>`, external `<link rel="stylesheet">`, external `<script>`, and inline `<script>` elements.
- **Secret redaction:** `CSPNonce`, `PageOptions`, `TemplateData`, `HeaderEntry`, `RouteConfig`, and `Config` redact nonces, CSRF tokens, header values, and URL credentials/queries/fragments across `String`, `GoString`, `Format`, `LogValue`, `MarshalText`, and `MarshalJSON`. Download HTTP errors report status codes only and never echo remote response bodies.
- **Download controls (`graphiql:download-assets`):**
  - Preflights all seven URLs and SRI digests before sending any network request.
  - Enforces HTTPS unless `AllowInsecureDownloadHTTP` is enabled.
  - Refuses all HTTP redirects unless the target hostname is explicitly listed in `AllowedDownloadRedirectHosts` (at most 5 hops, stripping `Authorization` and `Cookie` headers on redirects).
  - Applies a per-attempt whole-request `context.WithTimeout` deadline (`30s` default) and a per-file response size cap (`5 MiB` default).
  - Verifies SRI digests in constant time (`crypto/subtle.ConstantTimeCompare`) before touching disk.
  - Uses `os.OpenRoot` with per-segment `Lstat` + `OpenRoot` + `os.SameFile` checks to block symlink traversal, writing to exclusive temporary files (`O_CREATE|O_EXCL`) before atomic rename.

## What your application must still enforce

- **Authentication and authorization:** `RouteGroupWeb` enables sessions and CSRF protection, not authentication or authorization. Whenever you enable GraphiQL outside `local`, attach explicit auth middleware in `RouteConfig.Middleware`.
- **Content Security Policy header:** Configure middleware that generates a fresh cryptographic nonce per request, stores it with `vite.WithCSPNonce(r.Context(), nonce)`, and emits a strict `Content-Security-Policy` response header.
- **Local asset directory permissions:** Local files served from `public/vendor/graphiql/` execute in the application's origin without cross-origin SRI attributes. Keep `public/vendor/graphiql/` read-only to the web server process in production.
- **GraphQL endpoint authorization and introspection policy:** GraphiQL is a client UI; enforce schema authorization, query depth/complexity limits, and introspection policy on your GraphQL server.
