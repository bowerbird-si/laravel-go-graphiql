# laravel-go-graphiql

Go port of [`mll-lab/laravel-graphiql`](https://github.com/mll-lab/laravel-graphiql) v4.2.0 for Go and Laravel for Go 0.3, serving the GraphiQL 4 IDE with SRI-pinned assets and CSP nonces.

This module serves the GraphiQL 4 browser IDE on configurable Laravel for Go routes with opt-in gating outside `local`, `html/template` escaping, per-request Content Security Policy nonces, `vendor:publish graphiql` view overrides, and integrity-verified local asset downloads.

| Package | What |
| --- | --- |
| `graphiql` | Validated URL, CSP nonce, header, local path, and W3C SRI types, pinned CDN asset metadata, and the `html/template` GraphiQL 4 HTML renderer. Standard library only. |
| `laravelgraphiql` | Laravel for Go 0.3 adapter: `Package`, environment-backed `Config`, route registration (`Name`, `Prefix`, `Domain`, `Group`, `Middleware`), `graphiql::index` views, local asset resolution, and `graphiql:download-assets`. |

| If you want to… | Read |
| --- | --- |
| Install the module and serve your first GraphiQL route | [Getting started](getting-started.md) |
| Configure environments, routes, middleware, CSRF, and download limits | [Configuration](configuration.md) |
| Serve local assets, download them with SRI checks, or override views | [Assets and views](assets-and-views.md) |
| Copy complete worked recipes for auth, multi-route, CSP, and `net/http` | [Cookbook](cookbook.md) |
| Map `mll-lab/laravel-graphiql` config keys and calls to Go | [Migrating from PHP](migrating-from-php.md) |
| Diagnose 404s, startup errors, CSRF failures, and download errors | [Troubleshooting](troubleshooting.md) |
| Review trust boundaries, validation, redaction, and download controls | [Security](security.md) |

Community package, not affiliated with Laravel.
