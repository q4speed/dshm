// Package system assembles the administrator-controlled runtime settings.
package system

import (
	"errors"
	"net"
	"strconv"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system/repository"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system/transport"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/config"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/mailer"
	"gorm.io/gorm"
)

func Retention(tx *gorm.DB) (int, error) { return repository.Retention(tx) }
func New(db *gorm.DB, dir string, capSessions func(*gorm.DB, int) error) *transport.Handler {
	return &transport.Handler{Service: &service.Service{
		Store: repository.Store{DB: db, CapSessions: capSessions}, Secrets: mailer.Vault{Dir: dir},
		Relay: func(m domain.Mail) service.Sender {
			return mailer.SMTP{Address: net.JoinHostPort(m.Host, strconv.Itoa(m.Port)), Encryption: m.Encryption, From: m.Sender, Username: m.Username, Password: m.Password}
		},
	}}
}

// A non-nil capture without a sender disables delivery in unconfigured development environments.
func DevelopmentMailpit(input *config.DevelopmentMailpit) (*service.Mailpit, error) {
	if input == nil {
		return &service.Mailpit{}, nil
	}
	m := domain.Mail{Host: input.Host, Port: input.Port, Encryption: "STARTTLS", Sender: input.Sender, Username: input.Username, Password: input.Password}
	if m.Validate() != nil || m.Username == "" || m.Password == "" {
		return nil, errors.New("invalid development Mailpit SMTP settings")
	}

	roots, err := mailer.MailpitTrust(input.Certificate, m.Host)
	if err != nil {
		return nil, err
	}
	return &service.Mailpit{
		TestRecipient: m.Sender,
		Sender: mailer.SMTP{
			Address:    net.JoinHostPort(m.Host, strconv.Itoa(m.Port)),
			Encryption: m.Encryption, From: m.Sender, Username: m.Username, Password: m.Password, RootCAs: roots,
		},
	}, nil
}
