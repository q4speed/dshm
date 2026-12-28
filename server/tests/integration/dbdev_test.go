//go:build dbverify

package integration_test

import (
	"context"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/config"
	"github.com/q4speed/1panel-dsh/server/scripts/dbdev"
	"gorm.io/gorm"
	"os"
	"testing"
	"time"
)

func draftSandbox(t *testing.T) *dbdev.Sandbox {
	t.Helper()
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	// t.Context is canceled before cleanup, so keep a separate rollback context.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	box, err := dbdev.Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := box.Close(); err != nil {
			t.Error(err)
		} else {
			t.Log("isolated schema removed, no upgrade history written")
		}
	})
	return box
}
func draftSchema(t *testing.T) *gorm.DB { t.Helper(); return draftSandbox(t).TX }
