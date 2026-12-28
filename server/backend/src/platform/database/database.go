// Package database owns the shared PostgreSQL pool. Repositories receive a GORM session.
package database

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Pool struct {
	ORM *gorm.DB
	sql *sql.DB
}

func Open(ctx context.Context, dsn string) (*Pool, error) {
	if dsn == "" {
		return nil, errors.New("missing database configuration")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		DisableAutomaticPing: true, Logger: logger.Default.LogMode(logger.Silent), TranslateError: true,
	})
	if err != nil {
		return nil, errors.New("invalid database configuration")
	}
	pool, err := db.DB()
	if err != nil {
		return nil, errors.New("database pool unavailable")
	}
	pool.SetMaxIdleConns(5)
	pool.SetMaxOpenConns(25)
	pool.SetConnMaxLifetime(30 * time.Minute)
	p := &Pool{ORM: db, sql: pool}
	if err := p.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return p, nil
}

func (p *Pool) Close() error { return p.sql.Close() }

func (p *Pool) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if p.sql.PingContext(ctx) != nil {
		return errors.New("database unavailable")
	}
	return nil
}
