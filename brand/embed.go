// Package brand embeds the icons of TiviLauncher. README.md explains the files.
package brand

import "embed"

// Icons holds icone/icone-<size>.png.
//
//go:embed icone/*.png
var Icons embed.FS
