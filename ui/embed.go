// Package ui contains the website. It needs no build step: just ES modules and CSS.
package ui

import (
	"embed"
	"io/fs"
)

//go:embed static
var files embed.FS

func Files() fs.FS {
	f, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	return f
}
