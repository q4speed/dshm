package app

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/migrations"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/config"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/database"
	"github.com/q4speed/1panel-dsh/server/backend/webui"
)

func Run(ctx context.Context, cmd string, log *slog.Logger) error {
	localAdmin := cmd == "init-admin" || cmd == "recover-admin"
	if localAdmin && !interactiveTerminal() {
		return errors.New("administrator commands require an interactive terminal")
	}
	if cmd == "migrate" || cmd == "migrate-status" || cmd == "check-db" || localAdmin {
		dsn, err := config.LoadDatabase(os.Getenv)
		if err != nil {
			return err
		}
		pool, err := database.Open(ctx, dsn)
		if err != nil {
			return err
		}
		defer pool.Close()
		if cmd == "check-db" {
			log.Info("PostgreSQL connection OK")
			return nil
		}
		migrator, err := pool.Migrations(migrations.Files)
		if err != nil {
			return err
		}
		if cmd == "migrate-status" || localAdmin {
			plan, err := migrator.Plan(ctx)
			if err != nil {
				return err
			}
			if localAdmin {
				if len(plan.Pending) != 0 {
					return errors.New("database migrations are pending, check migrate-status before initialization")
				}
				if err := accountSchema(ctx, pool); err != nil {
					return err
				}
				if cmd == "recover-admin" {
					x, err := identity.New(pool.ORM, "", system.Retention, nil).Service.IssueRecovery(ctx)
					if err != nil {
						return errors.New("recovery requires a single enabled administrator with a regular password and an approved account schema")
					}
					fmt.Fprintf(os.Stderr, "账号 %s 的本机恢复口令（仅显示一次）　%s\n截止 %s，限 1 次，仅用于设置新密码。请核验身份后单独交付。\n", x.LoginName, x.Password, x.ExpiresAt.Local().Format(time.RFC3339))
					return nil
				}
				return initializeAdmin(ctx, pool)
			}
			log.Info("database migration status", "current", plan.Current, "target", plan.Target, "pending", plan.Pending)
			return nil
		}
		applied, err := migrator.Up(ctx)
		if err != nil {
			return err
		}
		log.Info("migration complete", "applied", applied)
		return nil
	}
	if cmd != "serve" {
		return errors.New("expected serve, check-db, migrate-status, migrate, init-admin, recover-admin or version")
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	opts := Options{Log: log, Assets: webui.Assets(), Preview: cfg.Development}
	if !cfg.Development && opts.Assets == nil {
		return errors.New("production requires embedded web assets")
	}
	var pool *database.Pool
	if cfg.DatabaseURL != "" {
		pool, err = database.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer pool.Close()
		migrator, err := pool.Migrations(migrations.Files)
		if err != nil {
			return err
		}
		plan, err := migrator.Plan(ctx)
		if err != nil {
			return err
		}
		if len(plan.Pending) != 0 {
			return fmt.Errorf("database version %d needs migration to %d, back up and run migrate before serving", plan.Current, plan.Target)
		}
		if err := accountSchema(ctx, pool); err != nil {
			return err
		}
	}
	return serve(ctx, cfg, pool, opts)
}

// ServeDevelopment is used only by the loopback development command. It runs
// the same HTTP service against an already prepared, persistent database.
func ServeDevelopment(ctx context.Context, cfg config.Config, pool *database.Pool, log *slog.Logger) error {
	if !cfg.Development || cfg.DatabaseURL == "" || pool == nil {
		return errors.New("development requires a configured PostgreSQL database")
	}
	if err := initializeDevelopmentAdmin(ctx, pool); err != nil {
		return err
	}
	// Read Vite output directly so a frontend rebuild only needs a page refresh.
	return serve(ctx, cfg, pool, Options{Log: log, Assets: os.DirFS("frontend")})
}

func serve(ctx context.Context, cfg config.Config, pool *database.Pool, opts Options) error {
	gin.SetMode(gin.ReleaseMode)
	log := opts.Log
	if pool != nil {
		settings := system.New(pool.ORM, cfg.StateDir, identity.CapSessions)
		if cfg.Development {
			inbox, err := system.DevelopmentMailpit(cfg.DevMail)
			if err != nil {
				return err
			}
			settings.Service.Mailpit = inbox
			if inbox.Sender == nil {
				log.Warn("development email disabled: no Mailpit configuration")
			} else {
				log.Info("development email restricted to Mailpit", "host", cfg.DevMail.Host, "port", cfg.DevMail.Port)
			}
		}
		features, err := modules(ctx, pool, cfg.StateDir)
		if err != nil {
			return err
		}
		opts.Modules = append(features, settings.Routes())
		opts.Identity = identity.New(pool.ORM, cfg.StateDir, system.Retention, func(ctx context.Context) (service.Sender, error) {
			return settings.Service.Sender(ctx)
		})
		opts.Ready = pool.Ping
	} else {
		log.Warn("development without PostgreSQL")
	}
	if opts.Assets != nil {
		entry, err := config.ConsoleEntry(cfg.StateDir)
		if err != nil {
			return err
		}
		opts.ConsoleEntry = entry
	}
	handler, err := Router(opts)
	if err != nil {
		return err
	}
	s := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	defer ln.Close()
	log.Info("listening", "address", ln.Addr().String(), "tls", cfg.CertFile != "")
	if cfg.Development && opts.ConsoleEntry != "" {
		scheme := "http"
		if cfg.CertFile != "" {
			scheme = "https"
		}
		fmt.Printf("Local console  %s://%s%s\n", scheme, ln.Addr(), opts.ConsoleEntry)
	}
	done := make(chan error, 1)
	go func() {
		if cfg.CertFile != "" {
			done <- s.ServeTLS(ln, cfg.CertFile, cfg.KeyFile)
		} else {
			done <- s.Serve(ln)
		}
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := s.Shutdown(drain); err != nil {
			_ = s.Close()
			return err
		}
		return nil
	}
}
