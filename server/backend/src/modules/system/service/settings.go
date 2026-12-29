package service

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system/domain"
)

type Store interface {
	Login(context.Context) (domain.LoginView, error)
	SaveLogin(context.Context, domain.Actor, int64, int) error
	Mail(context.Context) (domain.StoredMail, error)
	SaveMail(context.Context, domain.Actor, domain.StoredMail, domain.StoredMail) error
	TestResult(context.Context, domain.Actor, bool) error
}
type Vault interface {
	SealExisting(string, []byte) ([]byte, error)
	Seal(string, []byte) ([]byte, error)
	Open([]byte, []byte) (string, error)
}
type Sender interface {
	Send(context.Context, string, string, string) error
}

// Mailpit overrides delivery only. A missing sender must never fall back to the saved relay.
type Mailpit struct {
	TestRecipient string
	Sender        Sender
}

type Service struct {
	Mailpit *Mailpit
	Store   Store
	Secrets Vault
	Relay   func(domain.Mail) Sender
}

func (s Service) SaveLogin(ctx context.Context, a domain.Actor, rev int64, x domain.Login) (domain.LoginView, error) {
	days, err := x.Value()
	if err == nil {
		err = s.Store.SaveLogin(ctx, a, rev, days)
	}
	return domain.FromDays(days, rev+1), err
}
func binding(m domain.Mail, id string) []byte {
	b, _ := json.Marshal([]any{"v1", "system_setting", "mail", "smtp_password", id, "smtp-v1", m.Host, m.Port, m.Encryption, m.Username})
	return b
}
func (s Service) mailView(m domain.StoredMail) domain.MailView {
	v := m.View()
	v.Mailpit = s.Mailpit != nil
	return v
}

func (s Service) Mail(ctx context.Context) (domain.MailView, error) {
	m, err := s.Store.Mail(ctx)
	return s.mailView(m), err
}

func (s Service) draft(ctx context.Context, rev int64, m *domain.Mail) (domain.StoredMail, error) {
	if err := m.Validate(); err != nil {
		return domain.StoredMail{}, err
	}
	old, err := s.Store.Mail(ctx)
	if err != nil {
		return old, err
	}
	if old.Revision != rev {
		return old, domain.Stale
	}
	// Never forward a saved credential to a different SMTP endpoint or user.
	if m.Username != "" && m.Password == "" && (!m.SameRelay(old.Mail) || len(old.EncryptedPassword) == 0) {
		return old, domain.FieldError("password")
	}
	return old, nil
}
func (s Service) SaveMail(ctx context.Context, a domain.Actor, rev int64, m domain.Mail) (domain.MailView, error) {
	old, err := s.draft(ctx, rev, &m)
	if err != nil {
		return domain.MailView{}, err
	}
	next := domain.StoredMail{Mail: m, Revision: rev + 1}
	if m.Password != "" {
		next.SecretID = old.SecretID
		if next.SecretID == "" || !m.SameRelay(old.Mail) {
			id, e := uuid.NewV7()
			if e != nil {
				return domain.MailView{}, e
			}
			next.SecretID = id.String()
		}
		seal := s.Secrets.Seal
		if old.SecretID != "" {
			seal = s.Secrets.SealExisting
		}
		next.EncryptedPassword, err = seal(m.Password, binding(m, next.SecretID))
		if err != nil {
			return domain.MailView{}, err
		}
	} else if m.Username != "" {
		next.SecretID = old.SecretID
		next.EncryptedPassword = old.EncryptedPassword
	}
	next.Password = ""
	err = s.Store.SaveMail(ctx, a, old, next)
	return s.mailView(next), err
}
func (s Service) relay(m domain.Mail, stored domain.StoredMail) (Sender, error) {
	if m.Host == "" {
		return nil, domain.Delivery
	}
	if m.Username != "" && m.Password == "" {
		secret, err := s.Secrets.Open(stored.EncryptedPassword, binding(m, stored.SecretID))
		if err != nil {
			return nil, domain.Delivery
		}
		m.Password = secret
	}
	return s.Relay(m), nil
}

// Resolve the current SMTP settings for each message.
func (s Service) Sender(ctx context.Context) (Sender, error) {
	if s.Mailpit != nil {
		if s.Mailpit.Sender == nil {
			return nil, domain.Delivery
		}
		return s.Mailpit.Sender, nil
	}
	m, err := s.Store.Mail(ctx)
	if err != nil {
		return nil, err
	}
	return s.relay(m.Mail, m)
}
func (s Service) TestMail(ctx context.Context, a domain.Actor, rev int64, m domain.Mail) error {
	old, err := s.draft(ctx, rev, &m)
	if err != nil {
		return err
	}

	var client Sender
	recipient := m.Sender
	if s.Mailpit != nil {
		// Validate the form as usual, but never pass its SMTP credentials or address to Mailpit.
		client, err = s.Sender(ctx)
		recipient = s.Mailpit.TestRecipient
	} else {
		client, err = s.relay(m, old)
	}
	if err == nil {
		err = client.Send(ctx, recipient, "test", "")
	}
	if e := s.Store.TestResult(ctx, a, err == nil); e != nil {
		return e
	}
	if err != nil {
		return domain.Delivery
	}
	return nil
}
