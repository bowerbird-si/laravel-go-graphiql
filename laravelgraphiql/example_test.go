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
