package unit_test

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/q4speed/1panel-dsh/server/backend/migrations"
)

// No frozen migrations until the first official release is explicitly confirmed.
func TestMigrationHistory(t *testing.T) {
	files, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile("../fixtures/migrations.sha256")
	if os.IsNotExist(err) {
		if len(files) != 1 || files[0] != "00001_baseline.sql" {
			t.Fatal("before the first release keep only 00001_baseline.sql, validate drafts with make db-verify")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(manifest)), "\n")
	if len(lines) > len(files) {
		t.Fatal("missing migrations: restore the original SQL files")
	}
	for i, line := range lines {
		name := files[i]
		sql, err := migrations.Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		expected := fmt.Sprintf("%x  %s", sha256.Sum256(sql), name)
		if strings.TrimSpace(line) != expected {
			t.Errorf("migration history changed at %s; restore previous migrations and append a new script", name)
		}
	}
}

func TestMigrationNumberAndName(t *testing.T) {
	files, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("no migration files", err)
	}
	pattern := regexp.MustCompile("^([0-9]{14})_[a-z][a-z0-9]*(_[a-z0-9]+)+[.]sql$")
	up := regexp.MustCompile("(?m)^-- \\+goose Up[ \\t\\r]*$")
	forbidden := regexp.MustCompile("(?im)^\\s*--\\s*(\\+goose\\s+no transaction|TODO: replace with transactional SQL)")
	seen := map[int64]bool{}
	for _, file := range files {
		number := int64(1)
		if file != "00001_baseline.sql" {
			match := pattern.FindStringSubmatch(file)
			if match == nil {
				t.Errorf("expected UTC timestamp, module and purpose in %s", file)
				continue
			}
			if _, err := time.Parse("20060102150405", match[1]); err != nil {
				t.Errorf("invalid UTC timestamp in %s", file)
			}
			number, _ = strconv.ParseInt(match[1], 10, 64)
		}
		if number == 0 || seen[number] {
			t.Errorf("invalid or duplicate migration number %s", file)
		}
		seen[number] = true
		body, err := migrations.Files.ReadFile(file)
		if err != nil || len(up.FindAll(body, -1)) != 1 || forbidden.Match(body) {
			t.Errorf("expected a completed transactional Goose Up migration in %s", file)
		}
	}
	if !seen[1] {
		t.Error("migration baseline is missing")
	}
}
