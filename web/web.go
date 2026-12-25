// Package web holds the control panel's page.
package web

import "embed"

// Files is what the browser loads.
//
//go:embed index.html app.css app.js model.js views.js overpass.woff2 overpass-mono.woff2
var Files embed.FS

// Names are the paths to serve. The first is the page itself.
var Names = []string{"{$}", "app.css", "app.js", "model.js", "views.js", "overpass.woff2", "overpass-mono.woff2"}
