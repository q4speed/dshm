package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Both verified and pending addresses remain reserved even while the account
// is disabled. For creation there is no owner to exclude.
func emailTaken(db *gorm.DB, ownerID, email string) (bool, error) {
	var taken bool
	err := db.Raw(`SELECT EXISTS (SELECT FROM accounts
		WHERE id IS DISTINCT FROM NULLIF(?,'')::uuid
		AND (lower(email)=lower(?) OR lower(pending_email)=lower(?)))`,
		ownerID, email, email).Row().Scan(&taken)
	return taken, err
}

func (s Store) EmailTaken(ctx context.Context, ownerID, email string) (bool, error) {
	return emailTaken(s.DB.WithContext(ctx), ownerID, email)
}

// Both address columns share one namespace. Acquire this lock before
// checking ownership in a separate READ COMMITTED statement, including
// when promoting a pending address. The per-column indexes alone cannot
// prevent an address from being verified on one account and pending on another.
func checkEmailOwner(tx *gorm.DB, accountID, email string) error {
	if err := tx.Exec(`SELECT pg_advisory_xact_lock(
		hashtextextended(current_schema()::text || ':account-email:' || lower(?), 0))`, email).Error; err != nil {
		return err
	}
	taken, err := emailTaken(tx, accountID, email)
	if err != nil {
		return err
	}
	if taken {
		return domain.EmailUsed
	}
	return nil
}

func challenge(tx *gorm.DB, hash, codeID string, lock bool) (l domain.Challenge, err error) {
	q := tx.Table("account_challenges").Where("secret_hash=? AND purpose IN ('verify_link','reset_link') AND consumed_at IS NULL AND expires_at>clock_timestamp()", hash)
	if codeID == "" {
		q = q.Where("is_code=false")
	} else {
		q = q.Where("is_code AND id=? AND locked_until IS NULL", codeID)
	}
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if q.Take(&l).Error != nil {
		return l, domain.LinkExpired
	}
	return
}
func (s Store) Lookup(ctx context.Context, hash string) (domain.Challenge, error) {
	return challenge(s.DB.WithContext(ctx), hash, "", false)
}
func (s Store) IssueCode(ctx context.Context, a domain.Actor, initial domain.Record, l domain.Challenge) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if a.Audience != "public" {
			caller, e := authenticate(tx, a.Digest, a.Audience, false)
			if e != nil {
				return e
			}
			a.Record = caller.Record
		}
		r, e := load(tx, "a.id=?", initial.ID, true)
		if e != nil || !r.Enabled || r.Revision != initial.Revision {
			return domain.Stale
		}
		// Serialize issuance per account. The legacy purpose identifies the
		// operation, while is_code distinguishes codes from outstanding links.
		var prev struct {
			Limited, Locked bool
			Attempts        int
		}
		if e = tx.Raw(`SELECT issued_at > clock_timestamp()-interval '60 seconds' AS limited,
 COALESCE(locked_until > clock_timestamp(),false) AS locked,
 CASE WHEN expires_at > clock_timestamp() AND locked_until IS NULL THEN failed_attempts ELSE 0 END AS attempts
 FROM account_challenges WHERE account_id=? AND purpose=? AND is_code FOR UPDATE`, r.ID, l.Purpose).Scan(&prev).Error; e != nil {
			return e
		}
		if prev.Locked {
			return domain.CodeLocked
		}
		if prev.Limited {
			return domain.CodeLimited
		}
		switch l.Purpose {
		case "verify_link":
			pending := r.PendingEmail != "" && r.PendingEmail == l.EmailSnapshot
			if a.Audience == "public" || r.ID != a.Record.ID {
				return domain.Forbidden
			}
			if e = checkEmailOwner(tx, r.ID, l.EmailSnapshot); e != nil {
				return e
			}
			if !pending && !l.ForProfile {
				if e = tx.Exec("UPDATE accounts SET pending_email=? WHERE id=?", l.EmailSnapshot, r.ID).Error; e != nil {
					if errors.Is(e, gorm.ErrDuplicatedKey) {
						return domain.EmailUsed
					}
					return e
				}
				if e = bump(tx, r.ID); e != nil {
					return e
				}
			}
		case "reset_link":
			if r.Email != l.EmailSnapshot || r.Email == "" || a.Audience != "public" {
				return domain.Forbidden
			}
		default:
			return domain.Invalid
		}
		e = tx.Exec(`INSERT INTO account_challenges(id,account_id,purpose,secret_hash,email_snapshot,issued_by,issued_at,expires_at,is_code,failed_attempts)
 VALUES(?,?,?,?,?,NULLIF(?,'')::uuid,clock_timestamp(),clock_timestamp()+interval '10 minutes',true,?)
 ON CONFLICT(account_id,purpose) DO UPDATE SET id=excluded.id,secret_hash=excluded.secret_hash,email_snapshot=excluded.email_snapshot,
 issued_by=excluded.issued_by,issued_at=excluded.issued_at,expires_at=excluded.expires_at,consumed_at=NULL,
 is_code=true,failed_attempts=excluded.failed_attempts,locked_until=NULL`, l.ID, r.ID, l.Purpose, l.SecretHash, l.EmailSnapshot, a.Record.ID, prev.Attempts).Error
		if e != nil {
			return e
		}
		return audit.Account(tx, a.RequestID, a.Record.ID, r.ID, "email.request", a.Audience, "success")
	})
}

func (s Store) ByEmail(ctx context.Context, email string) (domain.Record, error) {
	return load(s.DB.WithContext(ctx), "a.email_verified_at IS NOT NULL AND lower(a.email)=lower(?)", email, false)
}

// Pending addresses can explain why recovery was refused, but must never
// select a recipient or authorize a password change.
func (s Store) HasPendingEmail(ctx context.Context, email string) (bool, error) {
	var pending bool
	err := s.DB.WithContext(ctx).Raw(`SELECT EXISTS (
		SELECT FROM accounts WHERE enabled AND lower(pending_email)=lower(?)
	)`, email).Row().Scan(&pending)
	return pending, err
}

func (s Store) CancelCode(ctx context.Context, id string) error {
	return s.DB.WithContext(ctx).Exec(`UPDATE account_challenges SET consumed_at=clock_timestamp()
 WHERE id=? AND is_code AND consumed_at IS NULL AND expires_at>clock_timestamp()`, id).Error
}

// CheckCode commits failed attempts even when the caller receives an error.
// Complete rechecks the exact issuance under lock before changing the account.
func (s Store) CheckCode(ctx context.Context, id, purpose, email string, matches func(domain.Challenge) bool) (domain.Challenge, error) {
	var proof domain.Challenge
	var rejected error
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Table("account_challenges").Where(`account_id=? AND purpose=? AND is_code AND consumed_at IS NULL AND locked_until IS NULL AND expires_at>clock_timestamp()`, id, purpose).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&proof).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.InvalidCode
		}
		if err != nil {
			return err
		}
		if !strings.EqualFold(proof.EmailSnapshot, email) {
			return domain.InvalidCode
		}
		if matches(proof) {
			return nil
		}
		var locked bool
		if err = tx.Raw(`UPDATE account_challenges SET failed_attempts=failed_attempts+1,
 locked_until=CASE WHEN failed_attempts>=4 THEN clock_timestamp()+interval '10 minutes' END
 WHERE id=? RETURNING locked_until IS NOT NULL`, proof.ID).Row().Scan(&locked); err != nil {
			return err
		}
		rejected = domain.InvalidCode
		if locked {
			rejected = domain.CodeLocked
		}
		return nil
	})
	if err != nil {
		return domain.Challenge{}, err
	}
	if rejected != nil {
		return domain.Challenge{}, rejected
	}
	return proof, nil
}
