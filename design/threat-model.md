# Threat Model: `laravel-go-graphiql`

This document covers the security boundaries of `github.com/bowerbird-si/laravel-go-graphiql`
(root package `graphiql` and Laravel for Go adapter `laravelgraphiql`), which serve the GraphiQL 4
browser IDE and load third-party JavaScript and CSS assets.

## Assets and trust boundaries

1. **Application configuration (`Config`, `RouteConfig`, `PageOptions`, environment variables):**
   - Controls whether routes are registered, which paths, prefixes, domains, and middleware guard
     them, the GraphQL endpoint URLs, HTML title and language tag, custom headers, and asset URLs
     and SRI hashes.
   - Treated as operator-controlled, yet validated defensively so misconfiguration or request-derived
     values cannot inject script tags, unsafe URL schemes, or header control characters.
2. **Third-party CDN assets (React 18, ReactDOM 18, GraphiQL 4, Plugin Explorer 4, favicon):**
   - Loaded by the user's browser from third-party origins when local assets are absent, or fetched
     from remote origins by `graphiql:download-assets`.
   - Treated as untrusted over the network: the four scripts and two stylesheets carry HTML
     Subresource Integrity (`integrity="sha384-..."` and `crossorigin="anonymous"`), and all seven
     assets (including `favicon.ico`) are verified against their SHA-384 digests in constant time
     during `graphiql:download-assets`.
3. **Browser DOM and same-origin session:**
   - Because the GraphiQL page runs on the application's origin, any XSS on a GraphiQL route
     compromises user sessions and cookies on that origin.
4. **Local filesystem (`public/vendor/graphiql/`):**
   - Checked at request time for local asset overrides and written by `graphiql:download-assets`.
   - Local overrides omit cross-origin CDN SRI attributes, so write access to `public/vendor/graphiql/`
     controls JavaScript served on the application origin.

## Threats and mitigations

| Threat | Mitigation |
| --- | --- |
| **Unintended exposure outside local development** | When `GRAPHIQL_ENABLED` is unset, `Config.IsEnabled` enables routes only when `APP_ENV=local` and leaves routes unregistered in `production`, `staging`, `testing`, and custom environments unless explicitly enabled. |
| **XSS or `<script>` breakout via endpoint URL, title, header, or CSRF token** | All HTML text, attribute values, and JavaScript string literals are rendered through Go's context-aware `html/template` (escaping `<`, `>`, `&`, `'`, `"`, `\`, `U+2028`, and `U+2029` inside `<script>`). Validated by unit tests and Go fuzz targets in `fuzz_test.go`. |
| **Unsafe URL schemes (`javascript:`, `data:`, `vbscript:`) or protocol-relative URLs (`//`, `/\`)** | `EndpointURL`, `SubscriptionURL`, and `AssetURL` reject empty strings, surrounding whitespace, ASCII control bytes, protocol-relative paths, and disallowed schemes (`http`/`https` only for HTTP endpoints and assets; `ws`/`wss`/`http`/`https` for subscriptions). Validated by `fuzz_test.go`. |
| **CDN tampering or unpinned upstream asset changes** | Default CDN assets pin exact versions (`react@18.3.1`, `react-dom@18.3.1`, `graphiql@4.1.2`, `@graphiql/plugin-explorer@4.0.6`, commit-pinned favicon) with verified SHA-384 SRI digests and `crossorigin="anonymous"`. |
| **Strict Content Security Policy (CSP)** | Reads the per-request CSP nonce from `vite.CSPNonce(ctx)` (or `PageOptions.CSPNonce`), validates it (`[A-Za-z0-9+/=_-]`, `<= 512` bytes), redacts it from logs/formatting/marshaling, and emits `nonce="..."` on inline `<style>`, external `<link rel="stylesheet">`, external `<script>`, and inline `<script>` elements. |
| **Unpinned custom mirror, SSRF via redirect, slow-drip DoS, or symlink escape in `graphiql:download-assets`** | Preflights all seven asset URLs and SRI digests before sending any request when `VerifyDownloadIntegrity` is enabled; enforces HTTPS by default; refuses HTTP redirects by default unless the target host is in `AllowedDownloadRedirectHosts` (capped at 5 hops, HTTPS-only unless insecure HTTP is explicitly enabled); applies a whole-attempt `context.WithTimeout` deadline (`DownloadTimeout`, default 30s) with bounded retries (`[1s, 2s, 4s]`); enforces a per-file response byte cap (`MaxDownloadBytes`, default 5 MiB); verifies SRI hashes in constant time (`crypto/subtle.ConstantTimeCompare`) before writing; and opens `basePath` with `os.OpenRoot`, traversing `public` and every child segment with `Lstat` + `OpenRoot` + `os.SameFile` symlink checks, writing to an exclusive temporary file (`O_CREATE|O_EXCL`) and renaming atomically inside the leaf `os.Root`. |
| **Secret leakage in logs, errors, or JSON/text output** | `CSPNonce`, `PageOptions` headers/CSRF token, `RouteConfig` headers, and `ViewData` sensitive fields are redacted in `String`, `GoString`, `Format`, `LogValue`, `MarshalText`, and `MarshalJSON` outputs. Download diagnostics strip URL userinfo, query parameters, and fragments and report status codes without echoing remote response bodies. |
| **Missing authentication or authorization on non-local routes** | Registering a route with `RouteGroupWeb` enables sessions and CSRF protection but does not authenticate or authorize visitors on its own. Applications enabling GraphiQL outside `local` must attach authentication and authorization middleware via `RouteConfig.Middleware`. |

## Fuzz targets

- `FuzzParseURLsAndSRI` (`fuzz_test.go`): fuzzes `ParseEndpointURL`, `ParseSubscriptionURL`, `ParseAssetURL`, `ParseSRIHash`, `ParseCSPNonce`, and `ValidateLocalAssetPath` against arbitrary inputs.
- `FuzzRenderHTML` (`fuzz_test.go`): fuzzes `RenderHTML` across titles, endpoints, subscription URLs, nonces, language tags, custom headers, CSRF tokens, and custom assets, asserting case-insensitive `<script`/`</script` balance, absence of unescaped breakout sequences, and valid JSON/JS decoding of rendered literals.
