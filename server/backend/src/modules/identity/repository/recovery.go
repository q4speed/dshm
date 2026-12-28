package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/audit"
)

// Recovery is requested only from the server terminal. It does not replace
// the password or grant a console session until the owner sets a new password.
func (s Store) IssueRecovery(ctx context.Context, request, hash string) (out domain.Issued, err error) {
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(adminLockSQL, adminLock).Error; err != nil {
			return err
		}
		var ids []string
		if err := effectiveAdmins(tx).Pluck("a.id", &ids).Error; err != nil {
			return err
		}
		if len(ids) != 1 {
			return domain.Forbidden
		}
		r, e := load(tx, "a.id=?", ids[0], true)
		if e != nil || !r.EffectiveAdmin() {
			return domain.Forbidden
		}
		if e = tx.Exec("DELETE FROM account_setup_sessions WHERE account_id=? AND source='challenge'", r.ID).Error; e != nil {
			return e
		}
		id, e := uuid.NewV7()
		if e != nil {
			return e
		}
		e = tx.Raw(`INSERT INTO account_challenges(id,account_id,purpose,secret_hash,issued_at,expires_at)
 VALUES(?,?,'admin_recovery',?,clock_timestamp(),clock_timestamp()+interval '24 hours')
 ON CONFLICT(account_id,purpose) DO UPDATE SET id=excluded.id, secret_hash=excluded.secret_hash,
 issued_at=excluded.issued_at,expires_at=excluded.expires_at, consumed_at=NULL RETURNING expires_at`, id, r.ID, hash).Row().Scan(&out.ExpiresAt)
		if e != nil {
			return e
		}
		out.ID = r.ID
		out.LoginName = r.LoginName
		out.Uses = 1
		return audit.Account(tx, request, "", r.ID, "recovery.issue", "cli", "success")
	})
	return
}
func (s Store) RecoveryHash(ctx context.Context, id string) string {
	var hash string
	if s.DB.WithContext(ctx).Raw("SELECT secret_hash FROM account_challenges WHERE account_id=? AND purpose='admin_recovery' AND expires_at>clock_timestamp() AND consumed_at IS NULL", id).Row().Scan(&hash) != nil {
		return ""
	}
	return hash
}
func (s Store) Redeem(ctx context.Context, r domain.Record, hash, request string, digest []byte, remember bool) (out domain.Session, err error) {
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		x, e := load(tx, "a.id=?", r.ID, true)
		if e != nil || !x.EffectiveAdmin() || x.PasswordHash != r.PasswordHash {
			return domain.Unauthorized
		}
		var id string
		var deadline time.Time
		e = tx.Raw(`UPDATE account_challenges SET consumed_at=clock_timestamp() WHERE account_id=? AND purpose='admin_recovery'
 AND secret_hash=? AND consumed_at IS NULL AND expires_at>clock_timestamp() RETURNING id,expires_at`, r.ID, hash).Row().Scan(&id, &deadline)
		if e != nil {
			return domain.Unauthorized
		}
		if e = tx.Raw(`INSERT INTO account_setup_sessions(account_id,token_digest,source,audience,challenge_id,remember_me,expires_at)
 VALUES(?,?,'challenge','console',?,?,LEAST(clock_timestamp()+interval '15 minutes',?::timestamptz)) RETURNING expires_at`, r.ID, digest, id, remember, deadline).Row().Scan(&out.ExpiresAt); e != nil {
			return e
		}
		out.State = "setup"
		out.RemainingUses = new(int)
		return audit.Account(tx, request, r.ID, r.ID, "challenge.redeem", "console", "success")
	})
	return
}
