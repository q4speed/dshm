//go:build !webui

package webui

import "io/fs"

// API-only builds and backend tests do not require a frontend build.
func Assets() fs.FS { return nil }
