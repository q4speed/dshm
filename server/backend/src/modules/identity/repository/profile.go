package repository

import (
	"context"
	"errors"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/audit"
	"gorm.io/gorm"
)

// The caller holds the account lock and has rechecked the exact challenge.
// Check ownership again because a code does not reserve a new address.
func bindVerifiedEmail(tx *gorm.DB, id, email string) error {
	if err := checkEmailOwner(tx, id, email); err != nil {
		return err
	}
	if err := tx.Exec("UPDATE accounts SET email=?,pending_email=NULL,email_verified_at=clock_timestamp() WHERE id=?", email, id).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return domain.EmailUsed
		}
		return err
	}
	if err := tx.Exec("DELETE FROM account_challenges WHERE account_id=? AND purpose<>'admin_recovery'", id).Error; err != nil {
		return err
	}
	return nil
}

func (s Store) UpdateProfile(ctx context.Context, actor domain.Actor, change domain.ProfileChange) (out domain.Profile, err error) {
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		current, err := authenticate(tx, actor.Digest, actor.Audience, true)
		if err != nil {
			return err
		}
		r := current.Record
		if r.ID != actor.Record.ID {
			return domain.Forbidden
		}
		if r.Revision != change.Revision {
			return domain.Stale
		}
		renamed := r.DisplayName != change.DisplayName
		if proof := change.Verification; proof != nil {
			c, err := challenge(tx, proof.SecretHash, proof.ID, true)
			if err != nil || c.AccountID != r.ID || c.Purpose != "verify_link" || c.EmailSnapshot != proof.EmailSnapshot {
				return domain.InvalidCode
			}
			if err = bindVerifiedEmail(tx, r.ID, c.EmailSnapshot); err != nil {
				return err
			}
			if err = audit.Account(tx, actor.RequestID, r.ID, r.ID, "email.verify", actor.Audience, "success"); err != nil {
				return err
			}
		}
		if renamed {
			if err = tx.Exec("UPDATE accounts SET display_name=? WHERE id=?", change.DisplayName, r.ID).Error; err != nil {
				return err
			}
			if err = audit.Account(tx, actor.RequestID, r.ID, r.ID, "update", actor.Audience, "success"); err != nil {
				return err
			}
		}
		if renamed || change.Verification != nil {
			if err = bump(tx, r.ID); err != nil {
				return err
			}
		}
		updated, err := load(tx, "a.id=?", r.ID, false)
		if err != nil {
			return err
		}
		out = updated.Profile()
		return nil
	})
	if err != nil {
		s.failure(ctx, actor.RequestID, actor.Record.ID, actor.Record.ID, "update", actor.Audience, err)
	}
	return
}
