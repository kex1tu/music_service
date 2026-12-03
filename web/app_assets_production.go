//go:build production

package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var appAssets embed.FS

func AppAssets() fs.FS {
	assets, err := fs.Sub(appAssets, "dist")
	if err != nil {
		panic(err)
	}
	if err := ValidateAppAssets(assets); err != nil {
		panic(err)
	}
	return assets
}
