package web

import (
	"embed"
	"io/fs"
)

//go:embed all:openapiassets
var openapiAssets embed.FS

// OpenAPIAssets returns the embedded vendor directory for the API docs UI.
func OpenAPIAssets() fs.FS {
	sub, err := fs.Sub(openapiAssets, "openapiassets")
	if err != nil {
		panic(err)
	}

	return sub
}
