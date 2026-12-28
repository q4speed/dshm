// Package migrations contains production SQL only. Test migrations use a separate FS.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
