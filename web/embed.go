package web

import "embed"

// StaticFiles contains the production Vite output for the Go HTTP server.
//
//go:embed all:dist
var StaticFiles embed.FS
