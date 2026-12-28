//go:build dbverify

package integration_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
)

func TestDraftIdentity(t *testing.T) {
	tx := draftSchema(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if err := tx.Exec(query, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	count := func(table string, want int) {
		t.Helper()
		var n int
		if err := tx.Raw("SELECT count(*) FROM " + table).Row().Scan(&n); err != nil || n != want {
			t.Fatalf("unexpected row count in %s: %d (%v)", table, n, err)
		}
	}
	count("pg_constraint WHERE contype='f' AND connamespace=current_schema()::regnamespace AND conrelid::regclass::text IN ('accounts','account_local_credentials','account_sessions','account_setup_sessions','account_challenges','audit_events')", 0)
	count("pg_tables WHERE schemaname=current_schema() AND tablename IN ('accounts','account_local_credentials','account_sessions','account_setup_sessions','account_challenges','audit_events')", 6)
	install := identity.NewInstaller(tx)
	run := func(want error) {
		t.Helper()
		const example = "test-only-Admin1"
		if err := install.Initialize(tx.Statement.Context, example, example); !errors.Is(err, want) {
			t.Fatalf("initialization: %v, expected %v", err, want)
		}
	}
	for _, table := range []string{"account_local_credentials", "audit_events"} {
		allowed := "false"
		if table == "audit_events" {
			allowed = "result <> 'success'"
		}
		exec("ALTER TABLE " + table + " ADD CONSTRAINT inject_failure CHECK (" + allowed + ") NOT VALID")
		run(domain.ErrInstall)
		count("accounts", 0)
		count("account_local_credentials", 0)
		exec("ALTER TABLE " + table + " DROP CONSTRAINT inject_failure")
	}
	run(nil)
	run(domain.ErrInitialized)
	count("accounts WHERE login_name='admin' AND role='admin' AND enabled AND NOT client_access", 1)
	count("account_local_credentials WHERE password_kind='regular' AND password_hash LIKE '$argon2id$%'", 1)
	count("audit_events WHERE result='success' AND resource_id=(SELECT id::text FROM accounts)", 1)
	count("audit_events WHERE result='denied' AND reason_code='already_initialized'", 1)
	count("audit_events WHERE result='failure'", 2)
	count("account_sessions", 0)
	count("account_setup_sessions", 0)

	invalid := func(label, query string) {
		t.Helper()
		// Catch expected constraints without aborting the outer transaction.
		err := tx.Transaction(func(inner *gorm.DB) error { return inner.Exec(query).Error })
		if !errors.Is(err, gorm.ErrCheckConstraintViolated) && !errors.Is(err, gorm.ErrDuplicatedKey) {
			t.Fatalf("expected constraint failure for %s, got %v", label, err)
		}
	}
	invalid("empty hash", "UPDATE account_local_credentials SET password_hash=' '")
	invalid("missing counter", "UPDATE account_local_credentials SET password_kind='initial', temporary_expires_at=now()+interval '72 hours'")
	invalid("initial uses", "UPDATE account_local_credentials SET password_kind='initial', temporary_expires_at=now()+interval '72 hours',temporary_remaining_uses=4")
	invalid("reset uses", "UPDATE account_local_credentials SET password_kind='reset', temporary_expires_at=now()+interval '24 hours',temporary_remaining_uses=2")
	invalid("audit payload", "UPDATE audit_events SET changes='[]'::jsonb")
	invalid("missing verified time", "UPDATE accounts SET email='a@example.test'")
	invalid("setup origin", `INSERT INTO account_setup_sessions(token_digest,account_id,source,audience,expires_at)
        SELECT decode(repeat('01',32),'hex'),id,'challenge','console',now()+interval '5 min' FROM accounts`)
	invalid("digest", "INSERT INTO account_sessions(token_digest,account_id,audience) SELECT 'a',id,'client' FROM accounts")
	exec("UPDATE accounts SET email='a@example.test',email_verified_at=now()")
	exec("INSERT INTO accounts(id,login_name,display_name,client_access,pending_email) VALUES (?, 'member','测试',true,'pending@example.test')", uuid.New())
	invalid("pending email uniqueness", "UPDATE accounts SET pending_email='PENDING@example.test' WHERE login_name='admin'")
	invalid("verified email uniqueness", "UPDATE accounts SET email='A@example.test',email_verified_at=now(),pending_email=NULL WHERE login_name='member'")
	count("accounts WHERE pending_email IS NOT NULL AND email IS NULL", 1)
	exec("UPDATE account_local_credentials SET password_kind='initial',temporary_expires_at=now()+interval '72 hours',temporary_remaining_uses=3")
	for i := 0; i < 4; i++ {
		updated := tx.Exec("UPDATE account_local_credentials SET temporary_remaining_uses=temporary_remaining_uses-1 WHERE temporary_remaining_uses>0")
		if updated.Error != nil || (updated.RowsAffected == 1) != (i < 3) {
			t.Fatalf("unexpected redemption %d", i+1)
		}
	}
}
