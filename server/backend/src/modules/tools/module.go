package tools

import (
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/repository"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/transport"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/secrets"
	"gorm.io/gorm"
)

func New(db *gorm.DB, dir string) *transport.Handler {
	return &transport.Handler{Service: &service.Service{
		Store: repository.Store{DB: db}, Dir: dir, Vault: secrets.Vault{Dir: dir, Filename: "connectors-v1.key"},
		Probe: transport.Gateway{Client: httpx.UpstreamClient()}.Probe,
	}}
}
