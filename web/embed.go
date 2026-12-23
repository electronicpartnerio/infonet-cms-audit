package web

import "embed"

//go:embed index.html cms-audit.js audit.css
var Files embed.FS
