package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/term"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/database"
)

func interactiveTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
}

func accountSchema(ctx context.Context, pool *database.Pool) error {
	var ready bool
	err := pool.ORM.WithContext(ctx).Raw(`SELECT (SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='account_challenges' AND column_name IN ('is_code','failed_attempts','locked_until')) = 3 AND EXISTS(SELECT FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='account_setup_sessions' AND column_name='remember_me') AND EXISTS(SELECT FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='system_settings' AND column_name='setting_value' AND data_type='jsonb')
        AND NOT EXISTS(SELECT FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='model_providers' AND column_name='api_key_ciphertext') AND count(*) = 11 FROM pg_catalog.pg_tables
		WHERE schemaname = current_schema() AND tablename IN
		('accounts','account_local_credentials','account_sessions','account_setup_sessions','account_challenges','audit_events','system_settings','managed_secrets','model_providers','extensions','extension_versions')`).Row().Scan(&ready)
	if err != nil || !ready {
		return errors.New("account schema unavailable or incomplete, check the database structure before starting")
	}
	return nil
}

// initializeDevelopmentAdmin leaves existing accounts and credentials alone.
// The installer rechecks the empty installation under a database lock.
func initializeDevelopmentAdmin(ctx context.Context, pool *database.Pool) error {
	if err := accountSchema(ctx, pool); err != nil {
		return err
	}
	var initialized bool
	if err := pool.ORM.WithContext(ctx).Raw("SELECT EXISTS (SELECT FROM accounts)").Row().Scan(&initialized); err != nil {
		return err
	}
	if initialized {
		return nil
	}
	if !interactiveTerminal() {
		return errors.New("first startup requires an interactive terminal to set the administrator password")
	}
	return initializeAdmin(ctx, pool)
}

func initializeAdmin(ctx context.Context, pool *database.Pool) error {
	read := func(label string) ([]byte, error) {
		fmt.Fprint(os.Stderr, label)
		value, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			clear(value)
			return nil, errors.New("cannot read administrator password")
		}
		return value, nil
	}
	fmt.Fprintln(os.Stderr, "仅限首次安装。请首位管理员本人设置 admin 密码，8–128 位，含英文字母和数字。")
	password, err := read("输入密码　")
	if err != nil {
		return err
	}
	defer clear(password)
	confirm, err := read("确认密码　")
	if err != nil {
		return err
	}
	defer clear(confirm)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := identity.NewInstaller(pool.ORM).Initialize(ctx, string(password), string(confirm)); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "首位管理员 admin 已创建。")
	return nil
}
