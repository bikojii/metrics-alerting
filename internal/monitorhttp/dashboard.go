package monitorhttp

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed dashboard/*
var dashboard embed.FS

func Dashboard() http.Handler {
	files, err := fs.Sub(dashboard, "dashboard")
	if err != nil {
		panic(err)
	}
	return http.FileServer(http.FS(files))
}
