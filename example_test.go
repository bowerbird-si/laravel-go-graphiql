package graphiql_test

import (
	"fmt"
	"strings"

	"github.com/bowerbird-si/laravel-go-graphiql"
)

// The quick start: the README shows this example, and CI runs it.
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
