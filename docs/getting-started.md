# Getting started

Install `laravel-go-graphiql`, register the package in a Laravel for Go 0.3 application, or render GraphiQL HTML directly using the standard library.

## Prerequisites

- Go 1.27 or newer.
- For the Laravel adapter (`laravelgraphiql`): `go.laravel.com` v0.3.0.
- The root `graphiql` package uses only the Go standard library and requires no framework.

## Install

```shellscript
go get github.com/bowerbird-si/laravel-go-graphiql
```

## Register in Laravel for Go

Add `laravelgraphiql.New()` to `laravel.Options.Packages`:

```go
package main

import (
	laravel "go.laravel.com"

	"github.com/bowerbird-si/laravel-go-graphiql/laravelgraphiql"
)

func main() {
	laravel.Run(laravel.Options{
		Packages: []laravel.Package{
			laravelgraphiql.New(),
		},
	})
}
```

When `APP_ENV=local` and `GRAPHIQL_ENABLED` is unset, `GET /graphiql` serves GraphiQL 4 pointing at `/graphql` with pinned CDN assets carrying SHA-384 Subresource Integrity hashes.

Outside `APP_ENV=local` (`production`, `staging`, `testing`, or custom environments), routes stay disabled unless you opt in explicitly with `GRAPHIQL_ENABLED=true` or `cfg.Enabled = new(true)`. When enabling GraphiQL outside local development, attach authentication and authorization middleware to the route.

## Render HTML without a framework

Use the root `graphiql` package to render a complete HTML5 GraphiQL 4 document from any Go program or `net/http` server:

```go
package main

import (
	"fmt"
	"log"

	"github.com/bowerbird-si/laravel-go-graphiql"
)

func main() {
	html, err := graphiql.RenderHTML(
		graphiql.WithEndpoint("/graphql"),
		graphiql.WithSubscriptionEndpoint("wss://api.example.com/graphql"),
		graphiql.WithTitle("API Explorer"),
	)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Rendered %d bytes\n", len(html))
}
```

## Next

- Read [Configuration](configuration.md) to configure multiple routes, domains, prefixes, middleware, CSRF forwarding, and environment variables.
- Read [Assets and views](assets-and-views.md) to download assets locally with `graphiql:download-assets` or override `graphiql::index`.
- Read [Cookbook](cookbook.md) for worked end-to-end setups.
