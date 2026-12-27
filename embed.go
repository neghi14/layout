package main

import (
	"embed"
	"io/fs"
)

//go:embed all:template
var templateFS embed.FS

func templateRoot() fs.FS {
	sub, err := fs.Sub(templateFS, "template")
	if err != nil {
		panic(err)
	}
	return sub
}
