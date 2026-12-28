// Package web holds the web app. `make web` builds src/ into dist/, which is compiled into the binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

// Static returns the web app's files, with index.html at the top.
func Static() fs.FS {
	sub, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err) // dist is embedded at build time
	}
	return sub
}
