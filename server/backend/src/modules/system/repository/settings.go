// Package repository persists independent groups of instance settings.
package repository

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/database"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/audit"
	"gorm.io/gorm"
)

type Store struct {
	DB          *gorm.DB
	CapSessions func(*gorm.DB, int) error
}

func readDays(tx *gorm.DB) (int, int64, error) {
	var config domain.Login
	rev, found, err := readDocument(tx, loginKey, &config)
	if err != nil {
		return 0, 0, err
	}
	if !found {
		return 30, rev, nil
	}
	days, err := config.Value()
	if err != nil {
		return 0, 0, errors.New("invalid stored login settings")
	}
	return days, rev, nil
}

// The shared lock serializes logins with policy changes even before the first
// settings row exists. It is held until the new session has been committed.
func Retention(tx *gorm.DB) (int, error) {
	if err := tx.Exec("SELECT pg_advisory_xact_lock_shared(hashtextextended(current_schema()::text, 718242))").Error; err != nil {
		return 0, err
	}
	days, _, err := readDays(tx)
	return days, err
}
func (s Store) Login(ctx context.Context) (domain.LoginView, error) {
	days, revision, err := readDays(s.DB.WithContext(ctx))
	return domain.FromDays(days, revision), err
}
func (s Store) SaveLogin(ctx context.Context, a domain.Actor, expected int64, days int) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(current_schema()::text, 718242))").Error; err != nil {
			return err
		}
		old, rev, err := readDays(tx)
		if err != nil {
			return err
		}
		if expected != rev {
			return domain.Stale
		}
		next := domain.FromDays(days, rev+1).Login
		// Include days even when permanent, to clear the previous duration.
		patch := map[string]any{"permanent": next.Permanent, "days": next.Days}
		if err = saveDocument(tx, loginKey, expected, patch); err != nil {
			return err
		}
		if days > 0 && (old == 0 || days < old) {
			if err = s.CapSessions(tx, days); err != nil {
				return err
			}
		}
		return audit.Settings(tx, a.Request, a.ID, "login_settings", "update", "success", map[string]any{"before": domain.FromDays(old, rev).Login, "after": next})
	})
}

var mailOwner = database.SecretOwner{Type: "system_setting", Key: mailKey}

func (s Store) Mail(ctx context.Context) (m domain.StoredMail, err error) {
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var e error
		m, e = readMail(tx)
		return e
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return
}
func readMail(tx *gorm.DB) (domain.StoredMail, error) {
	var doc mailDocument
	rev, found, err := readDocument(tx, mailKey, &doc)
	if err != nil {
		return domain.StoredMail{}, err
	}
	if !found {
		return domain.StoredMail{Mail: domain.Mail{Encryption: "STARTTLS"}, Revision: rev}, nil
	}
	m := domain.Mail{Host: doc.Host, Port: doc.Port, Encryption: doc.Encryption, Sender: doc.Sender, Username: doc.Username}
	if e := m.Validate(); e != nil {
		return domain.StoredMail{}, errors.New("invalid stored mail settings")
	}
	vals, err := mailOwner.Read(tx)
	if err != nil {
		return domain.StoredMail{}, err
	}
	v := vals["smtp_password"]
	if (v.ID != "") != (m.Username != "") || v.ID != "" && v.EncryptionKeyID != "smtp-v1" {
		return domain.StoredMail{}, domain.Delivery
	}
	return domain.StoredMail{Mail: m, Revision: rev, EncryptedPassword: v.Ciphertext, SecretID: v.ID}, nil
}

func (s Store) SaveMail(ctx context.Context, a domain.Actor, old, m domain.StoredMail) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := saveDocument(tx, mailKey, old.Revision, mailFields(m)); err != nil {
			return err
		}
		fields := []string{}
		if m.Host != old.Host {
			fields = append(fields, "host")
		}
		if m.Port != old.Port {
			fields = append(fields, "port")
		}
		if m.Encryption != old.Encryption {
			fields = append(fields, "encryption")
		}
		if m.Username != old.Username {
			fields = append(fields, "username")
		}
		if m.Sender != old.Sender {
			fields = append(fields, "sender")
		}
		if !bytes.Equal(m.EncryptedPassword, old.EncryptedPassword) {
			if err := mailOwner.Replace(tx, old.SecretID, database.Secret{Slot: "smtp_password", ID: m.SecretID, Ciphertext: m.EncryptedPassword, EncryptionKeyID: "smtp-v1"}); err != nil {
				return err
			}
			fields = append(fields, "password")
		}
		return audit.Settings(tx, a.Request, a.ID, "mail_settings", "update", "success", map[string]any{"fields": fields})
	})
}
func (s Store) TestResult(ctx context.Context, a domain.Actor, success bool) error {
	result := "failure"
	if success {
		result = "success"
	}
	return audit.Settings(s.DB.WithContext(ctx), a.Request, a.ID, "mail_settings", "test", result, map[string]any{})
}
