// Package web embeds the page.
package web

import "embed"

//go:embed index.html app.js style.css vendor
var Files embed.FS
