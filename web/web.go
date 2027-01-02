package web

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"strings"
)

//go:embed index.html app.css app.js assist.js history.css history.js model.js versions.js views.js overpass.woff2 overpass-mono.woff2 ui/ui.css ui/ui.js ui/html.js ui/icons.js ui/parts.js ui/layout.js ui/layout.css ui/live.js ui/code.js ui/draw.js
var Files embed.FS

var Names = []string{"{$}", "app.css", "app.js", "assist.js", "history.css", "history.js", "model.js", "versions.js", "views.js", "overpass.woff2", "overpass-mono.woff2", "ui/ui.css", "ui/ui.js", "ui/html.js", "ui/icons.js", "ui/parts.js", "ui/layout.js", "ui/layout.css", "ui/live.js", "ui/code.js", "ui/draw.js"}

//go:embed all:editor/dist
var dist embed.FS

type Packed struct {
	Body []byte
	Tag  string
}

var Editor = func() map[string]Packed {
	out := map[string]Packed{}
	list, _ := fs.ReadDir(dist, "editor/dist")
	for _, f := range list {
		if name, ok := strings.CutSuffix(f.Name(), ".gz"); ok {
			b, _ := dist.ReadFile("editor/dist/" + f.Name())
			sum := sha256.Sum256(b)
			out[name] = Packed{b, `"` + hex.EncodeToString(sum[:8]) + `"`}
		}
	}
	return out
}()
