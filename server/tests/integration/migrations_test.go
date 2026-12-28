package integration_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/database"
)

// Run the real Goose provider against a scripted database/sql driver. Only
// the synthetic files below are executed. No PostgreSQL instance is needed.
func migrationFixture(t *testing.T) (*database.Migrator, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	files := fstest.MapFS{
		"00001_initial.sql":       {Data: []byte("-- +goose Up\nSELECT 1;\n")},
		"20260101000000_add.sql":  {Data: []byte("-- +goose Up\nSELECT 2;\n")},
		"20260201000000_fill.sql": {Data: []byte("-- +goose Up\nSELECT 3;\n")},
	}
	m, err := database.NewMigrator(db, files)
	if err != nil {
		t.Fatal(err)
	}
	return m, mock
}

const (
	addVersion  = 20260101000000
	fillVersion = 20260201000000
)

func expectBool(mock sqlmock.Sqlmock, query string, value bool) {
	mock.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"result"}).AddRow(value))
}

func expectHistory(mock sqlmock.Sqlmock, newestFirst ...int64) {
	rows := sqlmock.NewRows([]string{"version_id", "is_applied"})
	for _, v := range newestFirst {
		rows.AddRow(v, true)
	}
	mock.ExpectQuery("SELECT version_id, is_applied from goose_db_version ORDER BY id DESC").WillReturnRows(rows)
}

func expectPlan(mock sqlmock.Sqlmock, newestFirst ...int64) {
	mock.ExpectBegin()
	expectBool(mock, "SELECT EXISTS .*pg_tables.*goose_db_version", true)
	expectHistory(mock, newestFirst...)
	mock.ExpectRollback()
}

func TestMigrationPlanBeforeInitialization(t *testing.T) {
	for _, populated := range []bool{false, true} {
		t.Run(fmt.Sprintf("populated=%t", populated), func(t *testing.T) {
			m, mock := migrationFixture(t)
			mock.ExpectBegin()
			expectBool(mock, "SELECT EXISTS .*pg_tables.*goose_db_version", false)
			expectBool(mock, "SELECT EXISTS .*pg_catalog.pg_tables", populated)
			mock.ExpectRollback()
			plan, err := m.Plan(t.Context())
			if populated {
				if err == nil || !strings.Contains(err.Error(), "without Goose history") {
					t.Fatalf("untracked schema: %v", err)
				}
				return
			}
			if err != nil || plan.Current != 0 || plan.Target != fillVersion || len(plan.Pending) != 3 {
				t.Fatalf("fresh schema: %+v, %v", plan, err)
			}
		})
	}
}

func TestRefuseIncompatibleMigrationHistory(t *testing.T) {
	for name, history := range map[string][]int64{
		"newer":        {fillVersion + 1, fillVersion, addVersion, 1, 0},
		"gap":          {fillVersion, 1, 0},
		"unknown":      {2, 1, 0},
		"duplicate":    {1, 1, 0},
		"missing zero": {1},
		"empty table":  {},
	} {
		t.Run(name, func(t *testing.T) {
			m, mock := migrationFixture(t)
			expectPlan(mock, history...)
			if _, err := m.Up(t.Context()); err == nil {
				t.Fatal("unsafe migration allowed")
			}
		})
	}
}

func expectUpgrade(mock sqlmock.Sqlmock, history ...int64) {
	expectPlan(mock, history...)
	expectBool(mock, "SELECT EXISTS .*pg_tables.*goose_db_version", true)
	expectHistory(mock, history...)
	expectBool(mock, "SELECT pg_try_advisory_lock", true)
	expectHistory(mock, history...)
}

func expectCommittedSQL(mock sqlmock.Sqlmock, statement string, version int64) {
	mock.ExpectBegin()
	mock.ExpectExec(statement).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO goose_db_version").WithArgs(version, true).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}

func expectCompletion(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SELECT max.*FROM goose_db_version").WillReturnRows(sqlmock.NewRows([]string{"max"}).AddRow(fillVersion))
	expectBool(mock, "SELECT pg_advisory_unlock", true)
	expectPlan(mock, fillVersion, addVersion, 1, 0)
}

func TestFirstInstallInitializesHistoryAndRunsAllMigrations(t *testing.T) {
	m, mock := migrationFixture(t)
	mock.ExpectBegin()
	expectBool(mock, "SELECT EXISTS .*pg_tables.*goose_db_version", false)
	expectBool(mock, "SELECT EXISTS .*pg_catalog.pg_tables", false)
	mock.ExpectRollback()
	expectBool(mock, "SELECT EXISTS .*pg_tables.*goose_db_version", false)
	expectCommittedSQL(mock, "CREATE TABLE goose_db_version", 0)
	expectHistory(mock, 0)
	expectBool(mock, "SELECT pg_try_advisory_lock", true)
	expectHistory(mock, 0)
	expectCommittedSQL(mock, "SELECT 1;", 1)
	expectCommittedSQL(mock, "SELECT 2;", addVersion)
	expectCommittedSQL(mock, "SELECT 3;", fillVersion)
	expectCompletion(mock)
	if n, err := m.Up(t.Context()); err != nil || n != 3 {
		t.Fatalf("install: %d, %v", n, err)
	}
}

func TestConcurrentUpgradeRechecksAfterLock(t *testing.T) {
	m, mock := migrationFixture(t)
	expectPlan(mock, 1, 0)
	expectBool(mock, "SELECT EXISTS .*pg_tables.*goose_db_version", true)
	expectHistory(mock, 1, 0)
	expectBool(mock, "SELECT pg_try_advisory_lock", true)
	// Another instance committed the same upgrades before we got the lock.
	expectHistory(mock, fillVersion, addVersion, 1, 0)
	expectCompletion(mock)
	if n, err := m.Up(t.Context()); err != nil || n != 0 {
		t.Fatalf("concurrent upgrade: %d, %v", n, err)
	}
}

func TestUpgradeAcrossReleasesAndRepeat(t *testing.T) {
	m, mock := migrationFixture(t)
	expectPlan(mock, 1, 0)
	plan, err := m.Plan(t.Context())
	if err != nil || plan.Current != 1 || !slices.Equal(plan.Pending, []string{"20260101000000_add.sql", "20260201000000_fill.sql"}) {
		t.Fatalf("upgrade plan: %+v, %v", plan, err)
	}
	expectUpgrade(mock, 1, 0)
	expectCommittedSQL(mock, "SELECT 2;", addVersion)
	expectCommittedSQL(mock, "SELECT 3;", fillVersion)
	expectCompletion(mock)
	if n, err := m.Up(t.Context()); err != nil || n != 2 {
		t.Fatalf("upgrade: %d, %v", n, err)
	}
	expectPlan(mock, fillVersion, addVersion, 1, 0)
	if n, err := m.Up(t.Context()); err != nil || n != 0 {
		t.Fatalf("repeat: %d, %v", n, err)
	}
}

func TestFailedMigrationRollsBackAndResumes(t *testing.T) {
	m, mock := migrationFixture(t)
	expectUpgrade(mock, 1, 0)
	expectCommittedSQL(mock, "SELECT 2;", addVersion)
	mock.ExpectBegin()
	mock.ExpectExec("SELECT 3;").WillReturnError(errors.New("sensitive SQL error"))
	mock.ExpectRollback()
	expectBool(mock, "SELECT pg_advisory_unlock", true)
	n, err := m.Up(t.Context())
	if n != 1 || err == nil || !strings.Contains(err.Error(), "20260201000000_fill.sql") || strings.Contains(err.Error(), "sensitive") {
		t.Fatalf("unexpected partial failure: %d, %v", n, err)
	}

	retry, next := migrationFixture(t)
	expectUpgrade(next, addVersion, 1, 0)
	expectCommittedSQL(next, "SELECT 3;", fillVersion)
	expectCompletion(next)
	if n, err := retry.Up(t.Context()); err != nil || n != 1 {
		t.Fatalf("resume: %d, %v", n, err)
	}
}
