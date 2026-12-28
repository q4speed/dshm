package integration_test

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/config"
)

// Parse through the driver used by GORM, without opening sockets or mutating a database.
func TestPostgresConfiguration(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "config.yaml")
	data := []byte("postgresql:\n  host: db.invalid\n  port: 5432\n  database: app\n  username: 'test@host'\n  password: 'p #?:/@%''+'\n")
	if err := os.WriteFile(filename, data, 0600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"ONEPANEL_DSH_CONFIG": filename, "ONEPANEL_DSH_DB_PORT": "5544"}
	lookup := func(k string) string { return env[k] }
	dsn, err := config.LoadDatabase(lookup)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil || u.RawQuery != "" {
		t.Fatal("unexpected connection parameters in generated URL")
	}
	parsed, err := pgx.ParseConfig(dsn)
	if err != nil || parsed.Host != "db.invalid" || parsed.Port != 5544 || parsed.Database != "app" || parsed.User != "test@host" || parsed.Password != "p #?:/@%'+" {
		t.Fatal("PostgreSQL driver did not receive configured connection fields")
	}
	// A migration/check does not require HTTP settings, while serve validates them.
	env["ONEPANEL_DSH_MODE"] = "development"
	server, err := config.Load(lookup)
	if err != nil || server.DatabaseURL != dsn {
		t.Fatal("serve, check-db and migrate must use the same settings")
	}
}
