// Package web embeds the page.
package web

import "embed"

//go:embed index.html app.js case-extra.js style.css logo.svg widget.html widget.js vendor
var Files embed.FS
