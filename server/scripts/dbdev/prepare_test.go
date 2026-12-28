//go:build dbverify

package dbdev

import (
	"os"
	"testing"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/config"
)

func TestDraftReuseExistingTables(t *testing.T) {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	box, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := box.Close(); err != nil {
			t.Error(err)
		}
	}()
	tx := box.TX
	if err := Prepare(t.Context(), tx); err == nil {
		t.Fatal("persistent setup must reject the isolated test schema")
	}
	const pw = "TestOnly319"
	if err := identity.NewInstaller(tx).Initialize(t.Context(), pw, pw); err != nil {
		t.Fatal(err)
	}
	// Model an old draft without code columns in this rollback-only schema.
	if err := tx.Exec(`ALTER TABLE account_challenges RENAME TO current_challenges`).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`CREATE TABLE account_challenges AS SELECT 1 AS existing_row`).Error; err != nil {
		t.Fatal(err)
	}
	// Simulate the previous schema with no pending address index.
	if err := tx.Exec(`DROP INDEX accounts_pending_email_uidx`).Error; err != nil {
		t.Fatal(err)
	}
	// The existing pre-model draft in this isolated schema must gain only the new table.
	if err := tx.Exec("DROP TABLE model_providers").Error; err != nil {
		t.Fatal(err)
	}
	// Repeat the startup DDL decision and check idempotency.
	if err := prepareEmpty(tx); err != nil {
		t.Fatal(err)
	}
	if err := prepareEmpty(tx); err != nil {
		t.Fatal(err)
	}
	var preserved bool
	if err := tx.Raw(`SELECT EXISTS (
		SELECT FROM accounts a JOIN account_local_credentials c ON a.id=c.account_id
		WHERE a.login_name='admin' AND c.password_kind='regular'
	) AND EXISTS (SELECT FROM account_challenges WHERE existing_row=1 AND NOT is_code AND failed_attempts=0 AND locked_until IS NULL)
    AND to_regclass('accounts_pending_email_uidx') IS NOT NULL
    AND to_regclass('model_providers_updated_idx') IS NOT NULL AND to_regclass('model_providers') IS NOT NULL
    AND to_regclass('goose_db_version') IS NULL`).Row().Scan(&preserved); err != nil || !preserved {
		t.Fatalf("expected intact administrator and no migration history, err=%v", err)
	}
}
