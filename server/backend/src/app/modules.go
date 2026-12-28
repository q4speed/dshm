package app

import (
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/database"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

// modules is the only place to wire features. Pass each constructor only the dependencies it needs.
// A module with a database dependency must reject a nil pool instead of switching to sample data.
func modules(pool *database.Pool, dir string) []httpx.Module {
	return []httpx.Module{models.New(pool.ORM, dir).Routes()}
}
