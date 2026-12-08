package webui

import (
	"embed"
	"io/fs"
)

//go:embed assets/*
var assets embed.FS

func Assets() (fs.FS, error) {
	return fs.Sub(assets, "assets")
}
