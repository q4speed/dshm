// Package models wires the model service and its administration endpoints.
package models

import (
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/repository"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/transport"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/secrets"
	"gorm.io/gorm"
)

func New(db *gorm.DB, dir string) *transport.Handler {
	return &transport.Handler{Service: &service.Service{
		Store: repository.Store{DB: db}, Vault: secrets.Vault{Dir: dir, Filename: "models-v1.key"},
		Call: transport.NewGateway().Call,
	}}
}
