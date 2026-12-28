//go:build webui

// Package webui embeds the portal and console staged by make prepare-webui.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist/portal all:dist/console
var assets embed.FS

func Assets() fs.FS { return assets }
