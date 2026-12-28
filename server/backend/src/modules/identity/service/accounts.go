package service

import (
	"context"
	"crypto/rand"
	"strings"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
)

type Store interface {
	IssueRecovery(context.Context, string, string) (domain.Issued, error)
	RecoveryHash(context.Context, string) string
	Redeem(context.Context, domain.Record, string, string, []byte, bool) (domain.Session, error)
	Record(context.Context, string) (domain.Record, error)
	Detail(context.Context, string) (domain.Record, error)
	List(context.Context, domain.Query, []string) (domain.List, error)
	Mutate(context.Context, domain.Actor, domain.Mutation) (domain.Record, error)
	Authenticate(context.Context, []byte, string) (domain.Actor, error)
	Login(context.Context, domain.Record, []byte, string, string, bool) (domain.Session, error)
	Logout(context.Context, domain.Actor) error
	SetupRecord(context.Context, []byte, string) (domain.Record, error)
	Complete(context.Context, domain.PasswordUpdate) (domain.Session, error)
	ReportFailure(context.Context, string, string, string)
	UpdateProfile(context.Context, domain.Actor, domain.ProfileChange) (domain.Profile, error)
	IssueCode(context.Context, domain.Actor, domain.Record, domain.Challenge) error
	ByEmail(context.Context, string) (domain.Record, error)
	HasPendingEmail(context.Context, string) (bool, error)
	EmailTaken(context.Context, string, string) (bool, error)
	CheckCode(context.Context, string, string, string, func(domain.Challenge) bool) (domain.Challenge, error)
	CancelCode(context.Context, string) error
	Lookup(context.Context, string) (domain.Challenge, error)
}
type Sender interface {
	Send(ctx context.Context, to, purpose, secret string) error
}
type Service struct {
	Store     Store
	CodeKey   func(bool) ([]byte, error)
	Mail      func(context.Context) (Sender, error)
	Presence  Presence
	resetMail resetDeliveries
}

func (s *Service) Mutate(ctx context.Context, a domain.Actor, m domain.Mutation) (out domain.Issued, err error) {
	if m.Action == "create" {
		x := &m.Create
		x.LoginName, err = domain.NewLoginName(x.LoginName)
		if err != nil {
			return out, err
		}
		x.DisplayName, err = domain.DisplayName(x.DisplayName)
		if err != nil {
			return out, err
		}
		if x.ClientAccess == nil || x.Role != "admin" && x.Role != "user" {
			return out, domain.Invalid
		}
		x.Email = strings.TrimSpace(x.Email)
		if x.Email != "" && !domain.ValidEmail(x.Email) {
			return out, domain.InvalidEmail
		}
	}
	if m.Action == "create" || m.Action == "reset_password.replace" {
		out.Password = rand.Text()
		m.Hash = encodePassword(out.Password)
	}
	r, err := s.Store.Mutate(ctx, a, m)
	if err != nil {
		return domain.Issued{}, err
	}
	if out.Password != "" {
		out.ID = r.ID
		out.LoginName = r.LoginName
		out.ExpiresAt = r.TemporaryExpiresAt.UTC()
		out.Uses = r.TemporaryRemainingUses
		if m.Action == "reset_password.replace" && r.Email != "" {
			out.DeliveryID = s.sendResetPassword(a.Record.ID, r.ID, r.Email, out.Password)
		}
	}
	if m.Action != "create" && (m.Action != "update" || !r.ClientAccess || !r.Enabled) {
		s.Presence.Revoke(r.ID)
	}
	return out, nil
}

func (s *Service) Email(ctx context.Context, a domain.Actor, email, current string) error {
	email = strings.TrimSpace(email)
	if !domain.ValidEmail(email) {
		return domain.InvalidEmail
	}
	r, err := s.Store.Detail(ctx, a.Record.ID)
	if err != nil {
		return err
	}
	if current == "" {
		// A resend may only target the exact address already stored on the account.
		if r.Email != "" || !strings.EqualFold(r.PendingEmail, email) {
			return domain.InvalidEmail
		}
		return s.send(ctx, a, r, "verify_link", r.PendingEmail)
	}
	if !matches(r.PasswordHash, current) {
		return domain.WrongPassword
	}
	if strings.EqualFold(r.Email, email) {
		return domain.EmailUsed
	}
	return s.send(ctx, a, r, "verify_link", email)
}
func (s *Service) Recover(ctx context.Context, login, request string) {
	r, err := s.Store.Record(ctx, strings.ToLower(strings.TrimSpace(login)))
	if err == nil && r.Enabled && r.Email != "" {
		_ = s.send(ctx, domain.Actor{Audience: "public", RequestID: request}, r, "reset_link", r.Email)
	}
}
func (s *Service) Confirm(ctx context.Context, raw, pw, confirm, request string) error {
	hash := linkHash(raw)
	if hash == "" {
		return domain.LinkExpired
	}
	l, err := s.Store.Lookup(ctx, hash)
	if err != nil {
		return domain.LinkExpired
	}
	r, err := s.Store.Detail(ctx, l.AccountID)
	if err != nil || !r.Enabled {
		return domain.LinkExpired
	}
	source := "email.verify"
	if l.Purpose == "reset_link" {
		source = "password.recover"
	}
	_, err = s.save(ctx, r, domain.PasswordUpdate{Source: source, Link: hash, RequestID: request}, pw, confirm)
	return err
}
