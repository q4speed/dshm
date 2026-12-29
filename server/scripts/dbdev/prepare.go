package dbdev

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Prepare bootstraps an empty development database exactly once. Existing
// tables are never rebuilt. The application checks the required schema before
// allowing admin initialization or serving requests.
func Prepare(ctx context.Context, db *gorm.DB) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var schema string
		if err := tx.Raw("SELECT current_schema()").Row().Scan(&schema); err != nil || schema != "public" {
			return errors.New("development database must use the public schema")
		}
		if err := tx.Exec("SET LOCAL search_path TO public").Error; err != nil {
			return err
		}
		return prepareEmpty(tx)
	})
}

func prepareEmpty(tx *gorm.DB) error {
	if err := tx.Exec("SET LOCAL lock_timeout = '3s'").Error; err != nil {
		return err
	}
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(current_schema()::text, 718241))").Error; err != nil {
		return err
	}
	var used, versioned bool
	if err := tx.Raw(`SELECT count(*) > 0, count(*) FILTER (WHERE tablename='goose_db_version') > 0
		FROM pg_catalog.pg_tables WHERE schemaname=current_schema()`).Row().Scan(&used, &versioned); err != nil {
		return err
	}
	if versioned {
		return errors.New("development draft cannot be used with a versioned database")
	}
	if used {
		// Development drafts only. Existing verification and recovery links remain valid until expiry.
		var needsCodes bool
		if err := tx.Raw(`SELECT to_regclass('account_challenges') IS NOT NULL AND
 (SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema()
 AND table_name='account_challenges' AND column_name IN ('is_code','failed_attempts','locked_until')) < 3`).Row().Scan(&needsCodes); err != nil {
			return err
		}
		if needsCodes {
			if err := tx.Exec(`ALTER TABLE account_challenges
 ADD COLUMN IF NOT EXISTS is_code boolean NOT NULL DEFAULT false,
 ADD COLUMN IF NOT EXISTS failed_attempts smallint NOT NULL DEFAULT 0 CHECK (failed_attempts BETWEEN 0 AND 5),
 ADD COLUMN IF NOT EXISTS locked_until timestamptz`).Error; err != nil {
				return err
			}
		}
		if err := ensureEmailOwnership(tx); err != nil {
			return err
		}
		return ensureModules(tx)
	}
	statements, err := Statements()
	if err != nil {
		return err
	}
	for _, sql := range statements {
		if err := tx.Exec(sql).Error; err != nil {
			return err
		}
	}
	return nil
}

// A pre-release database may contain duplicate pending addresses. Never
// silently pick an owner, clear an address, or mark it as verified.
func ensureEmailOwnership(tx *gorm.DB) error {
	var duplicate bool
	if err := tx.Raw(`SELECT EXISTS (
		SELECT address FROM (
			SELECT lower(email) AS address FROM accounts WHERE email IS NOT NULL
			UNION ALL
			SELECT lower(pending_email) FROM accounts WHERE pending_email IS NOT NULL
		) addresses GROUP BY address HAVING count(*) > 1
	)`).Row().Scan(&duplicate); err != nil {
		return err
	}
	if duplicate {
		return errors.New("存在重复的已验证或待验证邮箱，请先核对账号归属。未修改任何邮箱")
	}
	return tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS accounts_pending_email_uidx
		ON accounts (lower(pending_email)) WHERE pending_email IS NOT NULL`).Error
}

// Add new module tables to unversioned development databases without replacing data.
func ensureModules(tx *gorm.DB) error {
	statements, err := Statements()
	if err != nil {
		return err
	}
	for _, table := range []string{"managed_secrets", "model_providers", "extensions", "extension_versions"} {
		var present bool
		if err := tx.Raw("SELECT to_regclass(?) IS NOT NULL", table).Row().Scan(&present); err != nil {
			return err
		}
		if present {
			continue
		}
		for _, sql := range statements {
			if strings.HasPrefix(sql, "CREATE TABLE "+table+" ") || strings.Contains(sql, " ON "+table+" (") {
				if err := tx.Exec(sql).Error; err != nil {
					return err
				}
			}
		}
	}
	return nil
}
