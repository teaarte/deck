package web

import (
	"embed"
	"io/fs"
)

// client is the built client in dist (go generate ./web) and the page of dist-missing that stands for it unbuilt.
//
//go:embed dist*
var client embed.FS

// FS is the built client, or the page that says it is not built when go build ran before the client's build.
func FS() fs.FS {
	dist, _ := fs.Sub(client, "dist")
	return Or(dist)
}

// Or is built when it holds the client's index.html, else the page that says the client is not built.
func Or(built fs.FS) fs.FS {
	if _, err := fs.Stat(built, "index.html"); err == nil {
		return built
	}
	missing, _ := fs.Sub(client, "dist-missing")
	return missing
}
