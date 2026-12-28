//go:build dbverify && webui

package integration_test

import (
	"crypto/rand"
	"os/exec"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/config"
	"github.com/q4speed/1panel-dsh/server/scripts/dbdev"
)

type browserFixture struct {
	*dbdev.Sandbox
	dir, entry, password string
}

func newBrowserFixture(t *testing.T) browserFixture {
	t.Helper()
	gin.SetMode(gin.ReleaseMode)
	b := browserFixture{Sandbox: draftSandbox(t), dir: t.TempDir(), password: rand.Text() + "a9"}
	entry, err := config.ConsoleEntry(b.dir)
	if err != nil {
		t.Fatal(err)
	}
	b.entry = entry
	if err := identity.NewInstaller(b.TX).Initialize(t.Context(), b.password, b.password); err != nil {
		t.Fatal(err)
	}
	return b
}

func (b browserFixture) run(t *testing.T, script, url string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "node", append([]string{"e2e/" + script, url + b.entry}, args...)...)
	cmd.Dir = ".." // server/tests
	cmd.Stdin = strings.NewReader(b.password)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v %s", script, err, strings.ReplaceAll(string(out), b.password, "[redacted]"))
	}
}
