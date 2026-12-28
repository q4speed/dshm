// Package repository coordinates persistent account state.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/audit"
)

// All changes which can remove the last effective admin must take this same
// transaction-level lock before reading the current administrator set.
const adminLockSQL = "SELECT pg_advisory_xact_lock(hashtextextended(current_schema()::text, ?))"
const adminLock int64 = 0x44534841444d494e

type AdminStore struct {
	DB     *gorm.DB
	Record func(*gorm.DB, string, uuid.UUID, audit.Outcome) error
}

func (s AdminStore) CreateInitialAdmin(ctx context.Context, requestID string, id uuid.UUID, hash string) error {
	if id == uuid.Nil || strings.TrimSpace(hash) == "" || s.Record == nil {
		return domain.ErrInstall
	}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(adminLockSQL, adminLock).Error; err != nil {
			return err
		}
		// Refuse to initialize a damaged or previously populated installation.
		var used bool
		if err := tx.Raw(`SELECT EXISTS (SELECT FROM accounts)
            OR EXISTS (SELECT FROM account_local_credentials)
            OR EXISTS (SELECT FROM account_sessions)
            OR EXISTS (SELECT FROM account_setup_sessions)
            OR EXISTS (SELECT FROM account_challenges)
            OR EXISTS (SELECT FROM audit_events WHERE module='identity' AND resource_type='account' AND result='success')`).Row().Scan(&used); err != nil {
			return err
		}
		if used {
			return domain.ErrInitialized
		}
		if err := tx.Exec(`INSERT INTO accounts (id,login_name,display_name,role,client_access)
            VALUES (?,'admin','系统管理员','admin',false)`, id).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO account_local_credentials (account_id,password_hash,password_kind)
            VALUES (?,?,'regular')`, id, hash).Error; err != nil {
			return err
		}
		return s.Record(tx, requestID, id, audit.Created)
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err == nil {
		return nil
	}
	result, cause := audit.Failed, domain.ErrInstall
	if errors.Is(err, domain.ErrInitialized) {
		result, cause = audit.AlreadyInitialized, domain.ErrInitialized
	}
	logctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if e := s.Record(s.DB.WithContext(logctx), requestID, uuid.Nil, result); e != nil {
		slog.Error("administrator audit unavailable", "request_id", requestID)
	}
	return cause
}
