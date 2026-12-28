# laravel-go-graphiql

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-graphiql/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-graphiql/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-graphiql) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-graphiql/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%2031%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`mll-lab/laravel-graphiql`](https://github.com/mll-lab/laravel-graphiql): GraphiQL IDE routes, HTML renderer with SRI and CSP nonces, configuration and asset downloader.

It serves the GraphiQL 4 browser IDE on configurable Laravel for Go 0.3 routes, with pinned CDN
assets carrying SHA-384 Subresource Integrity digests, per-request Content Security Policy nonces,
opt-in gating outside `local`, `vendor:publish graphiql` view overrides, and local asset downloading
via `graphiql:download-assets`. Use `laravelgraphiql` with Laravel for Go, or import the stdlib-only
root `graphiql` package directly without a framework.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-graphiql
```

Render GraphiQL HTML directly with the stdlib-only root package ([`example_test.go`](example_test.go)):

```go
package graphiql_test

import (
	"fmt"
	"strings"

	"github.com/bowerbird-si/laravel-go-graphiql"
)

func Example() {
	html, err := graphiql.RenderHTML(
		graphiql.WithEndpoint("/graphql"),
		graphiql.WithSubscriptionEndpoint("wss://api.example.com/graphql"),
		graphiql.WithTitle("API Explorer"),
	)
	if err != nil {
		panic(err)
	}
	fmt.Println(strings.Contains(html, "<title>API Explorer</title>"))
	fmt.Println(strings.Contains(html, `integrity="sha384-`))
	// Output:
	// true
	// true
}
```

Register GraphiQL in a Laravel for Go 0.3 application ([`laravelgraphiql/example_test.go`](laravelgraphiql/example_test.go)):

```go
package laravelgraphiql_test

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/bowerbird-si/laravel-go-graphiql/laravelgraphiql"
)

func ExampleNew() {
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "local",
		}),
		Packages: []laravel.Package{
			laravelgraphiql.New(func(cfg *laravelgraphiql.Config) {
				cfg.Routes = []laravelgraphiql.RouteConfig{
					{
						URI:      "/graphiql",
						Name:     "graphiql",
						Endpoint: "/graphql",
					},
				}
			}),
		},
	})
	if err != nil {
		panic(err)
	}
	defer func() { _ = app.Close() }()

	fmt.Println(laravelgraphiql.From(app.Context(context.Background())).Enabled())
	// Output:
	// true
}
```

CI compiles and runs both examples.

## PHP parity

<!-- kit:parity -->
Follows [mll-lab/laravel-graphiql](https://github.com/mll-lab/laravel-graphiql) 4.2.0 (commit `b70645ca18eb`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 24 | 16 | 8 | 0 | 31 | 2026-12-12 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-graphiql/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

Every deliberate difference recorded as `diverged` in [`parity.toml`](parity.toml):

- **Opt-in outside `local` (`config.enabled`):** When `GRAPHIQL_ENABLED` is unset, this package enables routes only when `APP_ENV=local` and leaves routes unregistered in `production`, `staging`, `testing`, and custom environments unless explicitly enabled with `GRAPHIQL_ENABLED=true` or `cfg.Enabled = new(true)`.
- **Pinned CDN versions with SRI (`asset.cdn-defaults`):** Default CDN asset URLs pin exact versions (`react@18.3.1`, `react-dom@18.3.1`, `graphiql@4.1.2`, `@graphiql/plugin-explorer@4.0.6`, and a commit-pinned favicon) with verified `sha384` Subresource Integrity digests; scripts and stylesheets emit `integrity` and `crossorigin="anonymous"`, and the favicon digest is verified during downloads.
- **Validated default endpoint (`config.route.endpoint`):** Every route defaults its endpoint to `/graphql` when omitted, and every configured endpoint URL is validated as a non-empty root-relative path or absolute `http://`/`https://` URL.
- **Context-aware HTML and JavaScript escaping with CSP nonces (`view.escaping`):** HTML text, HTML attributes, and JavaScript values inside `<script>` are rendered through Go's context-aware `html/template`, and configured Content Security Policy nonces (including `vite.CSPNonce(r)`) are emitted on `<style>`, stylesheet `<link>`, and `<script>` elements.
- **Strict URL validation (`controller.maybe-url`):** Every configured URL is validated: root-relative paths (excluding `//` and `/\`) and absolute `http://`/`https://` URLs (`ws://`/`wss://`/`http://`/`https://` for subscriptions) are preserved, while unsafe schemes (such as `javascript:`, `data:`, and `vbscript:`), invalid UTF-8, and ASCII control bytes are rejected.
- **Bound prefixed routes (`route.prefix`):** Each route binds its `RouteConfig` directly to its handler at registration time, so prefixed routes register under `/<prefix>/<uri>` and respond with `200 OK`.
- **View publishing via `vendor:publish graphiql` (`provider.publish`):** `vendor:publish graphiql` publishes `resources/views/vendor/graphiql/index.html`; configuration uses Go structs (`laravelgraphiql.Config`) and environment variables rather than a published config file.
- **No Lumen compatibility layer (`provider.lumen`):** Use `laravelgraphiql` with Laravel for Go 0.3, or the root `graphiql` package directly without a framework.

## Installation and configuration

Install the module:

```sh
go get github.com/bowerbird-si/laravel-go-graphiql
```

Register `laravelgraphiql.New()` in `laravel.Options.Packages`:

```go
laravel.Options{
	Packages: []laravel.Package{laravelgraphiql.New()},
}
```

With `APP_ENV=local`, `GET /graphiql` serves GraphiQL pointing at `/graphql`. Outside `local`, set
`GRAPHIQL_ENABLED=true` and attach authentication and authorization middleware to the route.

See the [guide](docs/index.md) for configuration, environment variables, local assets, custom views,
cookbook recipes, PHP migration, troubleshooting, and security notes.

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-graphiql` | `go.laravel.com` v0.4.0 | v0.4.0 | v0.4.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
31 tests · 31 PHP fixtures · 2 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-graphiql`](https://github.com/bowerbird-si/laravel-rust-graphiql): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, parity fixtures,
docs fixes, and new features. Contributions written with AI coding agents are welcome too; please
say what you checked. Run `scripts/kit ci` before opening a pull request, and see
[CONTRIBUTING.md](CONTRIBUTING.md). If you are unsure, open an issue first.

## Credits

Based on [mll-lab/laravel-graphiql](https://github.com/mll-lab/laravel-graphiql). Its licence notice
is in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
