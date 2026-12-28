package repository

import (
	"context"
	"errors"
	"time"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func authenticate(tx *gorm.DB, digest []byte, aud string, lock bool) (a domain.Actor, err error) {
	if len(digest) != 32 {
		return a, domain.Unauthorized
	}
	q := accounts(tx).Joins("JOIN account_sessions s ON a.id=s.account_id").
		Select(publicFields+",a.email,a.pending_email,s.expires_at").
		Where("s.token_digest=? AND s.audience=? AND s.revoked_at IS NULL AND (s.expires_at IS NULL OR s.expires_at>clock_timestamp())", digest, aud)
	var r struct {
		domain.Record
		ExpiresAt *time.Time
	}
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err = q.Take(&r).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return a, domain.Unauthorized
		}
		return a, err
	}
	if !r.Allowed(aud) || r.PasswordKind != "regular" {
		return a, domain.Unauthorized
	}
	return domain.Actor{Record: r.Record, Audience: aud, Digest: digest, Expires: r.ExpiresAt}, nil
}
func (s Store) Authenticate(ctx context.Context, digest []byte, aud string) (domain.Actor, error) {
	return authenticate(s.DB.WithContext(ctx), digest, aud, false)
}
func (s Store) Logout(ctx context.Context, a domain.Actor) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("UPDATE account_sessions SET revoked_at=clock_timestamp() WHERE token_digest=? AND audience=?", a.Digest, a.Audience).Error; err != nil {
			return err
		}
		return audit.Account(tx, a.RequestID, a.Record.ID, a.Record.ID, "logout", a.Audience, "success")
	})
}

func (s Store) Login(ctx context.Context, initial domain.Record, digest []byte, aud, request string, remember bool) (out domain.Session, err error) {
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r, e := load(tx, "a.id=?", initial.ID, true)
		if e != nil || r.PasswordHash != initial.PasswordHash || !r.Allowed(aud) {
			return domain.Unauthorized
		}
		action := "login"
		var expiry *time.Time
		if r.PasswordKind != "regular" || r.MustChangePassword {
			source := "forced"
			if r.PasswordKind != "regular" {
				source = r.PasswordKind
				var remaining int
				if e = tx.Raw(`UPDATE account_local_credentials SET temporary_remaining_uses=temporary_remaining_uses-1
 WHERE account_id=? AND temporary_remaining_uses>0 AND temporary_expires_at>clock_timestamp() RETURNING temporary_remaining_uses`, r.ID).Row().Scan(&remaining); e != nil {
					return domain.Unauthorized
				}
				out.RemainingUses = &remaining
			}
			action = source + ".redeem"
			e = tx.Raw(`INSERT INTO account_setup_sessions(account_id,token_digest,source,audience,remember_me,expires_at)
 VALUES(?,?,?,?,?,LEAST(clock_timestamp()+interval '15 minutes',?::timestamptz)) RETURNING expires_at`, r.ID, digest, source, aud, remember, r.TemporaryExpiresAt).Row().Scan(&expiry)
			out.State = "setup"
		} else {
			days, err := s.Retention(tx)
			if err != nil {
				return err
			}
			out, e = startSession(tx, r.ID, digest, aud, remember, request, days)
			if e == nil {
				view := r.Public()
				out.Account = &view
			}
			return e
		}
		if e != nil {
			return e
		}
		out.ExpiresAt = expiry
		return audit.Account(tx, request, r.ID, r.ID, action, aud, "success")
	})
	return
}

// startSession runs inside the transaction that checked the account and credentials.
func startSession(tx *gorm.DB, id string, digest []byte, aud string, remember bool, request string, days int) (domain.Session, error) {
	out := domain.Session{State: "active", Remember: remember}
	var signedIn time.Time
	err := tx.Raw(`INSERT INTO account_sessions(account_id,token_digest,audience,remember_me,signed_in_at,expires_at)
 SELECT ?,?,?,?,t,t+NULLIF(?,0)*interval '24 hours' FROM (SELECT clock_timestamp() AS t) AS stamp RETURNING signed_in_at,expires_at`, id, digest, aud, remember, days).Row().Scan(&signedIn, &out.ExpiresAt)
	if err != nil {
		return domain.Session{}, err
	}
	if err = tx.Exec("UPDATE accounts SET last_login_at=? WHERE id=?", signedIn, id).Error; err != nil {
		return domain.Session{}, err
	}
	return out, audit.Account(tx, request, id, id, "login", aud, "success")
}

// CapSessions is called in the same transaction as a shorter login policy.
func CapSessions(tx *gorm.DB, days int) error {
	return tx.Exec(`UPDATE account_sessions SET expires_at=signed_in_at+?*interval '24 hours'
 WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at>signed_in_at+?*interval '24 hours')`, days, days).Error
}

func (s Store) ReportFailure(ctx context.Context, request, source, action string) {
	s.failure(ctx, request, "", "", action, source, domain.Unauthorized)
}

func (s Store) SetupRecord(ctx context.Context, digest []byte, aud string) (domain.Record, error) {
	var id string
	if err := s.DB.WithContext(ctx).Raw("SELECT account_id FROM account_setup_sessions WHERE token_digest=? AND audience=? AND expires_at>clock_timestamp()", digest, aud).Row().Scan(&id); err != nil {
		return domain.Record{}, domain.Unauthorized
	}
	r, err := s.Detail(ctx, id)
	if err != nil {
		return r, err
	}
	if e := s.DB.WithContext(ctx).Raw("SELECT COALESCE(c.secret_hash,'') FROM account_setup_sessions s LEFT JOIN account_challenges c ON c.id=s.challenge_id AND c.account_id=s.account_id WHERE s.token_digest=?", digest).Row().Scan(&r.RecoveryHash); e != nil {
		return r, domain.Unauthorized
	}
	return r, nil
}
func (s Store) Complete(ctx context.Context, p domain.PasswordUpdate) (out domain.Session, err error) {
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r, err := load(tx, "a.id=?", p.AccountID, true)
		if err != nil || !r.Enabled || r.PasswordHash != p.OldHash {
			return domain.Unauthorized
		}
		audience := p.Actor.Audience
		var remember bool
		switch p.Source {
		case "password.change":
			if _, err = authenticate(tx, p.Actor.Digest, audience, false); err != nil {
				return err
			}
		case "password.setup":
			var source string
			if err = tx.Raw(`SELECT source,remember_me FROM account_setup_sessions WHERE account_id=? AND token_digest=? AND audience=? AND expires_at>clock_timestamp()`, r.ID, p.SetupDigest, audience).Row().Scan(&source, &remember); err != nil || !r.Allowed(audience) {
				return domain.Unauthorized
			}
			if source == "challenge" {
				var valid bool
				if tx.Raw("SELECT EXISTS (SELECT 1 FROM account_challenges c JOIN account_setup_sessions s ON s.challenge_id=c.id AND c.account_id=s.account_id WHERE s.token_digest=? AND c.purpose='admin_recovery' AND c.consumed_at IS NOT NULL AND c.expires_at>clock_timestamp())", p.SetupDigest).Row().Scan(&valid) != nil || !valid || audience != "console" {
					return domain.Unauthorized
				}
			}
			if source == "forced" && !r.MustChangePassword || source != "forced" && source != "challenge" && source != r.PasswordKind {
				return domain.Unauthorized
			}
		case "email.verify", "password.recover":
			audience = "public"
			if p.CodeID != "" && p.Actor.Audience != "" {
				audience = p.Actor.Audience
				verified, e := authenticate(tx, p.Actor.Digest, audience, false)
				if e != nil || verified.Record.ID != r.ID {
					return domain.Unauthorized
				}
			}
			link, err := challenge(tx, p.Link, p.CodeID, true)
			if err != nil || link.AccountID != r.ID {
				return domain.LinkExpired
			}
			if link.Purpose == "reset_link" {
				if p.Source != "password.recover" || link.EmailSnapshot != r.Email {
					return domain.LinkExpired
				}
			} else {
				if link.Purpose != "verify_link" || p.Source != "email.verify" || p.Hash != "" ||
					link.EmailSnapshot != r.PendingEmail || r.PendingEmail == "" || r.PasswordKind != "regular" {
					return domain.LinkExpired
				}
				if err = bindVerifiedEmail(tx, r.ID, r.PendingEmail); err != nil {
					return err
				}
				if err = bump(tx, r.ID); err != nil {
					return err
				}
				return audit.Account(tx, p.RequestID, r.ID, r.ID, p.Source, audience, "success")
			}
		default:
			return domain.Invalid
		}
		if p.Hash == "" {
			return domain.Invalid
		}
		if err = tx.Exec(`UPDATE account_local_credentials SET password_hash=?,password_kind='regular',password_changed_at=clock_timestamp(),temporary_expires_at=NULL,temporary_remaining_uses=NULL,must_change_password=false WHERE account_id=?`, p.Hash, r.ID).Error; err != nil {
			return err
		}
		if err = bump(tx, r.ID); err != nil {
			return err
		}
		// Take the policy lock before touching session rows, in the same order as a policy update.
		var days int
		if p.Source == "password.setup" {
			days, err = s.Retention(tx)
			if err != nil {
				return err
			}
		}
		if err = revoke(tx, r.ID, "", true); err != nil {
			return err
		}
		if err = audit.Account(tx, p.RequestID, r.ID, r.ID, p.Source, audience, "success"); err != nil {
			return err
		}
		if p.Source == "password.setup" {
			out, err = startSession(tx, r.ID, p.SessionDigest, audience, remember, p.RequestID, days)
			return err
		}
		return nil
	})
	return
}
