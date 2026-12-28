// Package identity assembles the identity module's dependencies.
package identity

import (
	"context"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/repository"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/transport"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/audit"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/mailer"
	"gorm.io/gorm"
)

func NewInstaller(db *gorm.DB) service.Installer {
	return service.Installer{Store: repository.AdminStore{DB: db, Record: audit.InitialAdmin}}
}

func New(db *gorm.DB, dir string, retention func(*gorm.DB) (int, error), mail func(context.Context) (service.Sender, error)) *transport.Handler {
	return &transport.Handler{Service: &service.Service{Store: repository.Store{DB: db, Retention: retention}, Mail: mail, CodeKey: mailer.Vault{Dir: dir}.CodeKey}}
}

// CapSessions applies a shorter retention policy within the settings transaction.
func CapSessions(tx *gorm.DB, days int) error { return repository.CapSessions(tx, days) }
