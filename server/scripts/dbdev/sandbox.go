package dbdev

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/config"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/database"
	"gorm.io/gorm"
)

// Sandbox owns one database transaction for an automated test.
// It has no commit path, uses only the randomly named schema and never runs Goose.
type Sandbox struct {
	TX     *gorm.DB
	pool   *database.Pool
	schema string
}

func Open(ctx context.Context, cfg config.Config) (*Sandbox, error) {
	if !cfg.Development || cfg.DatabaseURL == "" {
		return nil, errors.New("an existing development database is required")
	}
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	tx := pool.ORM.WithContext(ctx).Begin()
	if tx.Error != nil {
		pool.Close()
		return nil, errors.New("cannot begin draft transaction")
	}
	s := &Sandbox{TX: tx, pool: pool, schema: "dsh_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")}
	ok := false
	defer func() {
		if !ok {
			_ = s.Close()
		}
	}()
	for _, sql := range []string{"SET LOCAL lock_timeout = '3s'", "CREATE SCHEMA " + s.schema, "SET LOCAL search_path TO " + s.schema} {
		if tx.Exec(sql).Error != nil {
			return nil, errors.New("cannot establish isolated schema")
		}
	}
	var active string
	if tx.Raw("SELECT current_schema()").Row().Scan(&active) != nil || active != s.schema {
		return nil, errors.New("unexpected search path")
	}
	if err = prepareEmpty(tx); err != nil {
		return nil, err
	}
	ok = true
	return s, nil
}
func (s *Sandbox) Close() error {
	defer s.pool.Close()
	if s.TX.Rollback().Error != nil {
		return errors.New("draft transaction rollback failed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var exists bool
	if s.pool.ORM.WithContext(ctx).Raw("SELECT EXISTS (SELECT FROM pg_namespace WHERE nspname=?)", s.schema).Row().Scan(&exists) != nil || exists {
		return errors.New("could not verify isolated schema rollback")
	}
	return nil
}

// Serialize HTTP requests using the same transaction. A disconnected browser
// must not cancel a statement halfway through a savepoint and poison the draft.
func (s *Sandbox) Console(h http.Handler) http.Handler {
	var mu sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			h.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/client/") {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		h.ServeHTTP(w, r.WithContext(context.WithoutCancel(r.Context())))
	})
}
