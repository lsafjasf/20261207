package main

import (
	"embed"
	"io/fs"
)

//go:embed web
var webEmbed embed.FS

func webFiles() fs.FS {
	sub, err := fs.Sub(webEmbed, "web")
	if err != nil {
		panic(err)
	}
	return sub
}
