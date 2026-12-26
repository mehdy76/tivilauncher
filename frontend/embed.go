// Package frontend embeds the built interface. Run "npm run build" first.
package frontend

import "embed"

// Dist holds the files under "dist".
//
//go:embed all:dist
var Dist embed.FS
