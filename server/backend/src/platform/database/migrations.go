package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
	goosedb "github.com/pressly/goose/v3/database"
	"github.com/pressly/goose/v3/lock"
)

// Migrator keeps version checks read-only and delegates all writes to Goose.
type Migrator struct {
	db       *sql.DB
	store    goosedb.StoreExtender
	provider *goose.Provider
}

type MigrationPlan struct {
	Current int64
	Target  int64
	Pending []string
}

func (p *Pool) Migrations(files fs.FS) (*Migrator, error) {
	return NewMigrator(p.sql, files)
}

func NewMigrator(db *sql.DB, files fs.FS) (*Migrator, error) {
	store, err := goosedb.NewStore(goose.DialectPostgres, goose.DefaultTablename)
	if err != nil {
		return nil, err
	}
	pg, ok := store.(goosedb.StoreExtender)
	if !ok {
		return nil, errors.New("PostgreSQL migration history inspection unavailable")
	}
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, err
	}
	provider, err := goose.NewProvider(goose.DialectCustom, db, files,
		goose.WithStore(pg), goose.WithDisableGlobalRegistry(true), goose.WithSessionLocker(locker))
	if err != nil {
		return nil, err
	}
	return &Migrator{db: db, store: pg, provider: provider}, nil
}

// Plan avoids Provider.HasPending, which can initialize the version table on an empty database.
func (m *Migrator) Plan(ctx context.Context) (MigrationPlan, error) {
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return MigrationPlan{}, errors.New("cannot start read-only migration check")
	}
	defer tx.Rollback()

	exists, err := m.store.TableExists(ctx, tx)
	if err != nil {
		return MigrationPlan{}, errors.New("cannot check for database migration history")
	}
	var history []*goosedb.ListMigrationsResult
	if exists {
		history, err = m.store.ListMigrations(ctx, tx)
		if err != nil {
			return MigrationPlan{}, errors.New("cannot read database migration history")
		}
		if len(history) == 0 {
			return MigrationPlan{}, errors.New("empty migration history table, check the database backup")
		}
	} else {
		// Missing history on a populated schema could mean a damaged restore.
		var populated bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
            SELECT 1 FROM pg_catalog.pg_tables WHERE schemaname = current_schema()
        )`).Scan(&populated); err != nil {
			return MigrationPlan{}, errors.New("cannot inspect database schema")
		}
		if populated {
			return MigrationPlan{}, errors.New("existing tables without Goose history, verify schema and restore or baseline explicitly")
		}
	}
	return migrationPlan(m.provider.ListSources(), history)
}

// Goose lists the newest entry first, ending with the initial version 0.
// Only a prefix of the packaged history can be upgraded safely.
func migrationPlan(sources []*goose.Source, history []*goosedb.ListMigrationsResult) (MigrationPlan, error) {
	if len(sources) == 0 {
		return MigrationPlan{}, errors.New("no migrations packaged")
	}
	plan := MigrationPlan{Target: sources[len(sources)-1].Version}
	applied := 0
	if len(history) > 0 {
		zero := history[len(history)-1]
		if zero.Version != 0 || !zero.IsApplied {
			return MigrationPlan{}, errors.New("missing initial Goose version 0")
		}
		for i := len(history) - 2; i >= 0; i-- {
			row := history[i]
			if row.Version > plan.Target {
				return MigrationPlan{}, fmt.Errorf("database version %d is newer than package target %d", row.Version, plan.Target)
			}
			if !row.IsApplied || applied >= len(sources) || sources[applied].Version != row.Version {
				return MigrationPlan{}, fmt.Errorf("database migration history differs from package at version %d", row.Version)
			}
			applied++
			plan.Current = row.Version
		}
	}
	plan.Pending = make([]string, 0, len(sources)-applied)
	for _, next := range sources[applied:] {
		plan.Pending = append(plan.Pending, next.Path)
	}
	return plan, nil
}

// Up is the only schema-writing entry point. Each SQL file and its version
// record commit together. Re-read the history before declaring success.
func (m *Migrator) Up(ctx context.Context) (int, error) {
	plan, err := m.Plan(ctx)
	if err != nil || len(plan.Pending) == 0 {
		return 0, err
	}
	results, err := m.provider.Up(ctx)
	if err != nil {
		var partial *goose.PartialError
		if errors.As(err, &partial) {
			return len(partial.Applied), fmt.Errorf("migration %s failed after %d committed migrations", partial.Failed.Source.Path, len(partial.Applied))
		}
		return 0, errors.New("database migration failed, check migrate-status before retrying")
	}
	plan, err = m.Plan(ctx)
	if err != nil {
		return len(results), err
	}
	if len(plan.Pending) != 0 {
		return len(results), fmt.Errorf("incomplete database migration, next script %s", plan.Pending[0])
	}
	return len(results), nil
}
