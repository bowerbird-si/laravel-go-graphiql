package laravelgraphiql

import (
	"embed"
	"io/fs"
)

//go:embed views/index.html
var embeddedViews embed.FS

func defaultViewsFS() fs.FS {
	sub, err := fs.Sub(embeddedViews, "views")
	if err != nil {
		panic(err)
	}
	return sub
}
