package unit_test

import (
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/config"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfiguration(t *testing.T) {
	for _, tc := range []struct {
		mode, listen, dsn, cert, key string
		valid                        bool
	}{
		{"development", "127.0.0.1:8180", "", "", "", true},
		{"development", "0.0.0.0:8180", "", "", "", false},
		{"dev", "", "", "", "", false},
		{"production", "", "", "cert", "key", false},
		{"production", "", "postgres", "", "", false},
		{"production", "", "postgres", "cert", "key", true},
		{"", "", "postgres", "cert", "", false},
	} {
		env := map[string]string{"ONEPANEL_DSH_CONFIG": "../fixtures/e2e.yaml", "ONEPANEL_DSH_MODE": tc.mode, "ONEPANEL_DSH_LISTEN": tc.listen, "ONEPANEL_DSH_DATABASE_URL": tc.dsn, "ONEPANEL_DSH_TLS_CERT": tc.cert, "ONEPANEL_DSH_TLS_KEY": tc.key}
		_, err := config.Load(func(key string) string { return env[key] })
		if (err == nil) != tc.valid {
			t.Errorf("invalid config result %v: %v", tc, err)
		}
	}
}

func TestEntryPerInstallation(t *testing.T) {
	dir := t.TempDir()
	first, err := config.ConsoleEntry(dir)
	if err != nil {
		t.Fatal(err)
	}
	same, err := config.ConsoleEntry(dir)
	if err != nil || same != first {
		t.Fatal("entry changed")
	}
	other, err := config.ConsoleEntry(t.TempDir())
	if err != nil || first == other || first == "/admin/" {
		t.Fatal("invalid entry")
	}
	if err = os.WriteFile(filepath.Join(dir, "console-entry"), []byte("admin"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = config.ConsoleEntry(dir); err == nil {
		t.Fatal("damaged state ignored")
	}
}

func TestYAMLAndEnvironmentPrecedence(t *testing.T) {
	if config.DefaultPath != "/opt/1panel-dsh/conf/config.yaml" {
		t.Fatal("unexpected default path")
	}
	settings := map[string]string{"ONEPANEL_DSH_CONFIG": "../../config.example.yaml"}
	env := func(k string) string { return settings[k] }
	c, err := config.Load(env)
	if err != nil || !c.Development || c.Listen != "127.0.0.1:8180" || c.DatabaseURL != "" {
		t.Fatal("blank template must allow a local preview without a database")
	}
	if _, err = config.LoadDatabase(env); err == nil {
		t.Fatal("check-db and migrate must refuse empty connection settings")
	}
	settings["ONEPANEL_DSH_MODE"] = "production"
	settings["ONEPANEL_DSH_LISTEN"] = "192.0.2.10:443"
	settings["ONEPANEL_DSH_STATE_DIR"] = "state"
	settings["ONEPANEL_DSH_TLS_CERT"] = "cert"
	settings["ONEPANEL_DSH_TLS_KEY"] = "key"
	settings["ONEPANEL_DSH_DATABASE_URL"] = "postgres://db.invalid/example"
	c, err = config.Load(env)
	if err != nil || c.Development || c.Listen != "192.0.2.10:443" || c.StateDir != "state" || c.CertFile != "cert" || c.KeyFile != "key" || c.DatabaseURL != settings["ONEPANEL_DSH_DATABASE_URL"] {
		t.Fatal("server overrides ignored", err)
	}
}

func TestInvalidConfigNeverExposesCredentials(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	env := func(k string) string {
		if k == "ONEPANEL_DSH_CONFIG" {
			return path
		}
		return ""
	}
	if _, err := config.Load(env); err == nil {
		t.Fatal("missing explicitly configured file must fail")
	}
	for _, data := range []string{
		"postgresql:\n  password: [sensitive\n",
		"postgresql:\n  passwrod: sensitive\n",
		"server:\n  mode: development\n---\npostgresql:\n  password: sensitive\n",
		"server:\n  mode: development\npostgresql:\n  port: 65536\n",
		"server:\n  mode: development\npostgresql:\n  password: sensitive\n",
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.Load(env); err == nil || strings.Contains(err.Error(), "sensitive") {
			t.Fatal("invalid configuration not safely rejected")
		}
	}
}

func TestLegacySettingsDoNotBlockStartup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("server:\n  mode: development\nlogin_days: 30\nmail:\n  address: ''\n"), 0600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"ONEPANEL_DSH_CONFIG": path, "ONEPANEL_DSH_LOGIN_DAYS": "invalid", "ONEPANEL_DSH_MAIL_ADDRESS": "invalid"}
	if _, err := config.Load(func(key string) string { return env[key] }); err != nil {
		t.Fatal(err)
	}
}
