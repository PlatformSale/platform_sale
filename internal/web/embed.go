package web

import (
	"embed"
	"io/fs"
)

//go:embed templates/*.html static/*
var assets embed.FS

//go:embed all:dist
var dist embed.FS

// OfficeAssets returns the embedded office SPA build output.
func OfficeAssets() fs.FS {
	sub, err := fs.Sub(dist, "dist/office")
	if err != nil {
		panic(err)
	}

	return sub
}
