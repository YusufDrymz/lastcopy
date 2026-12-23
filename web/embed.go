// Package web holds the browser side of lastcopy. Plain files, no build step.
package web

import "embed"

//go:embed index.html *.css js
var Files embed.FS
