package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct {
	DB        *gorm.DB
	Retention func(*gorm.DB) (int, error)
}

const publicFields = "a.id,a.display_name,a.login_name,a.role,a.enabled,a.client_access,a.created_at,a.last_login_at,a.revision,c.password_kind,c.must_change_password"

func accounts(tx *gorm.DB) *gorm.DB {
	return tx.Table("accounts AS a").Joins("JOIN account_local_credentials c ON a.id=c.account_id")
}

func effectiveAdmins(tx *gorm.DB) *gorm.DB {
	return accounts(tx).Where("a.enabled AND a.role='admin' AND c.password_kind='regular'")
}

func load(tx *gorm.DB, by string, value any, lock bool) (r domain.Record, err error) {
	q := accounts(tx).Select(publicFields+",a.email,a.pending_email,c.password_hash,c.temporary_remaining_uses,c.temporary_expires_at").Where(by, value)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err = q.Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = domain.NotFound
	}
	return
}
func (s Store) Record(ctx context.Context, login string) (domain.Record, error) {
	return load(s.DB.WithContext(ctx), "a.login_name=?", login, false)
}
func (s Store) Detail(ctx context.Context, id string) (domain.Record, error) {
	return load(s.DB.WithContext(ctx), "a.id=?", id, false)
}

func (s Store) List(ctx context.Context, q domain.Query, online []string) (out domain.List, err error) {
	if !q.Valid() {
		return out, domain.Invalid
	}
	db := s.DB.WithContext(ctx)
	out.Items = []domain.ManagedAccount{}
	out.Page = q.Page
	out.PageSize = q.PageSize
	// This scalar subquery returns NULL unless exactly one admin can sign in.
	// Never let a search, filter or page boundary change the protection.
	soleAdmin := effectiveAdmins(db).Select("min(a.id::text)").Having("count(*) = 1")
	err = db.Table("accounts").Select(`count(*) AS total,
		count(*) FILTER(WHERE enabled) AS enabled,
		count(*) FILTER(WHERE NOT enabled) AS disabled,
		count(*) FILTER(WHERE id IN ?) AS online,
		(?) AS sole_admin_id`, online, soleAdmin).Scan(&out.Stats).Error
	if err != nil {
		return
	}
	rows := accounts(db)
	if q.Keyword != "" {
		// strpos treats %, _ and backslash as literal user input.
		rows = rows.Where(`(strpos(lower(a.display_name),lower(?))>0 OR strpos(a.login_name,lower(?))>0
			OR strpos(lower(a.email),lower(?))>0 OR strpos(lower(a.pending_email),lower(?))>0)`,
			q.Keyword, q.Keyword, q.Keyword, q.Keyword)
	}
	if q.Role != "" {
		rows = rows.Where("a.role=?", q.Role)
	}
	if q.Enabled != "" {
		rows = rows.Where("a.enabled=?", q.Enabled == "true")
	}
	if q.Online == "true" {
		rows = rows.Where("a.id IN ?", online)
	} else if q.Online == "false" && len(online) > 0 {
		rows = rows.Where("a.id NOT IN ?", online)
	}
	if err = rows.Count(&out.Total).Error; err != nil {
		return
	}
	col := "a.created_at"
	if q.SortBy == "lastLoginAt" {
		col = "a.last_login_at"
	}
	dir := strings.ToUpper(q.SortOrder)
	var records []domain.Record
	err = rows.Select(publicFields + ",a.email,a.pending_email").Order(col + " " + dir + " NULLS LAST, a.id " + dir).Limit(q.PageSize).Offset((q.Page - 1) * q.PageSize).Scan(&records).Error
	present := map[string]bool{}
	for _, v := range online {
		present[v] = true
	}
	for _, r := range records {
		r.Online = present[r.ID]
		out.Items = append(out.Items, r.Managed())
	}
	return
}

func revoke(tx *gorm.DB, id, audience string, clearLinks bool) error {
	cond := "account_id = ?"
	args := []any{id}
	if audience != "" {
		cond += " AND audience = ?"
		args = append(args, audience)
	}
	if err := tx.Exec("UPDATE account_sessions SET revoked_at=clock_timestamp() WHERE revoked_at IS NULL AND "+cond, args...).Error; err != nil {
		return err
	}
	if err := tx.Exec("DELETE FROM account_setup_sessions WHERE "+cond, args...).Error; err != nil {
		return err
	}
	if clearLinks {
		return tx.Exec("DELETE FROM account_challenges WHERE account_id=?", id).Error
	}
	return nil
}

func (s Store) Mutate(ctx context.Context, actor domain.Actor, m domain.Mutation) (out domain.Record, err error) {
	if actor.Audience != "console" {
		return out, domain.Forbidden
	}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Recheck both the caller and the remaining admins after waiting for
		// competing account changes. READ COMMITTED gives these queries a fresh snapshot.
		if err := tx.Exec(adminLockSQL, adminLock).Error; err != nil {
			return err
		}
		current, err := authenticate(tx, actor.Digest, "console", true)
		if err != nil {
			return err
		}
		if m.Action == "create" {
			if m.Hash == "" || m.Create.ClientAccess == nil {
				return domain.Invalid
			}
			id, err := uuid.NewV7()
			if err != nil {
				return err
			}
			x := m.Create
			if x.Email != "" {
				if err = checkEmailOwner(tx, id.String(), x.Email); err != nil {
					return err
				}
			}
			insert := tx.Exec(`INSERT INTO accounts(id,login_name,display_name,role,client_access,pending_email)
				VALUES(?,?,?,?,?,NULLIF(?,'')) ON CONFLICT (login_name) DO NOTHING`,
				id, x.LoginName, x.DisplayName, x.Role, *x.ClientAccess, x.Email)
			if errors.Is(insert.Error, gorm.ErrDuplicatedKey) {
				return domain.EmailUsed
			}
			if insert.Error != nil {
				return insert.Error
			}
			if insert.RowsAffected == 0 {
				return domain.Conflict
			}
			if err = tx.Exec("INSERT INTO account_local_credentials(account_id,password_hash,password_kind,temporary_expires_at,temporary_remaining_uses) VALUES(?,?,'initial',clock_timestamp()+interval '72 hours',3)", id, m.Hash).Error; err != nil {
				return err
			}
			out, err = load(tx, "a.id=?", id, false)
			if err != nil {
				return err
			}
			return audit.Account(tx, actor.RequestID, actor.Record.ID, out.ID, m.Action, "console", "success")
		}
		before, err := load(tx, "a.id=?", m.ID, true)
		if err != nil {
			return err
		}
		if before.Revision != m.Revision {
			return domain.Stale
		}
		if before.ID == current.Record.ID && (m.Action == "delete" || m.Action == "reset_password.replace") {
			return domain.Forbidden
		}
		out = before
		if m.Action == "update" {
			if err = m.Patch.Apply(&out); err != nil {
				return err
			}
		}
		if before.EffectiveAdmin() && (!out.EffectiveAdmin() || m.Action == "delete" || m.Action == "reset_password.replace") {
			var others int64
			if err = effectiveAdmins(tx).Where("a.id<>?", m.ID).Count(&others).Error; err != nil {
				return err
			}
			if others == 0 {
				return domain.LastAdmin
			}
		}
		action := m.Action
		switch action {
		case "update":
			if err = tx.Exec("UPDATE accounts SET display_name=?,role=?,client_access=?,enabled=?,revision=revision+1,updated_at=clock_timestamp() WHERE id=?", out.DisplayName, out.Role, out.ClientAccess, out.Enabled, m.ID).Error; err != nil {
				return err
			}
			if err = tx.Exec("UPDATE account_local_credentials SET must_change_password=? WHERE account_id=?", out.MustChangePassword, m.ID).Error; err != nil {
				return err
			}
			if before.MustChangePassword && !out.MustChangePassword {
				if err = tx.Exec("DELETE FROM account_setup_sessions WHERE account_id=? AND source='forced'", m.ID).Error; err != nil {
					return err
				}
			}
			if before.Enabled != out.Enabled {
				action = "enable"
				if !out.Enabled {
					action = "disable"
					if err = revoke(tx, m.ID, "", true); err != nil {
						return err
					}
					if err = tx.Exec("UPDATE account_local_credentials SET temporary_remaining_uses=0 WHERE account_id=? AND password_kind<>'regular'", m.ID).Error; err != nil {
						return err
					}
				}
			}
			if before.ClientAccess && !out.ClientAccess {
				if err = revoke(tx, m.ID, "client", false); err != nil {
					return err
				}
			}
			if before.Role == "admin" && out.Role != "admin" {
				if err = tx.Exec("DELETE FROM account_challenges WHERE account_id=? AND purpose='admin_recovery'", m.ID).Error; err != nil {
					return err
				}
				if err = revoke(tx, m.ID, "console", false); err != nil {
					return err
				}
			}
		case "delete":
			for _, table := range []string{"account_setup_sessions", "account_sessions", "account_challenges", "account_local_credentials"} {
				if err = tx.Exec("DELETE FROM "+table+" WHERE account_id=?", m.ID).Error; err != nil {
					return err
				}
			}
			if err = tx.Exec("DELETE FROM accounts WHERE id=?", m.ID).Error; err != nil {
				return err
			}
		case "reset_password.replace":
			if !before.Enabled {
				return domain.Inactive
			}
			if m.Hash == "" {
				return domain.Invalid
			}
			if err = tx.Exec("UPDATE account_local_credentials SET password_hash=?,password_kind='reset',must_change_password=false,password_changed_at=clock_timestamp(),temporary_expires_at=clock_timestamp()+interval '24 hours',temporary_remaining_uses=1 WHERE account_id=?", m.Hash, m.ID).Error; err != nil {
				return err
			}
			if err = revoke(tx, m.ID, "", true); err != nil {
				return err
			}
			if err = bump(tx, m.ID); err != nil {
				return err
			}
			out, err = load(tx, "a.id=?", m.ID, false)
			if err != nil {
				return err
			}
		case "sessions.revoke":
			if err = revoke(tx, m.ID, "client", false); err != nil {
				return err
			}
		default:
			return domain.Invalid
		}
		return audit.Account(tx, actor.RequestID, actor.Record.ID, m.ID, action, "console", "success")
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		s.failure(ctx, actor.RequestID, actor.Record.ID, m.ID, m.Action, "console", err)
	}
	return
}
func bump(tx *gorm.DB, id string) error {
	return tx.Exec("UPDATE accounts SET revision=revision+1,updated_at=clock_timestamp() WHERE id=?", id).Error
}

func (s Store) failure(ctx context.Context, request, actor, target, action, source string, cause error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	result := "failure"
	if errors.Is(cause, domain.Forbidden) || errors.Is(cause, domain.Unauthorized) || errors.Is(cause, domain.LastAdmin) {
		result = "denied"
	}
	if audit.Account(s.DB.WithContext(ctx), request, actor, target, action, source, result) != nil {
		audit.Warn(request)
	}
}
