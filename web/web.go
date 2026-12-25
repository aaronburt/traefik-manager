package web

import "embed"

//go:embed index.html app.css app.js model.js views.js overpass.woff2 overpass-mono.woff2
var Files embed.FS

var Names = []string{"{$}", "app.css", "app.js", "model.js", "views.js", "overpass.woff2", "overpass-mono.woff2"}
