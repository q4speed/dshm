//go:build dbverify && webui

package integration_test

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/q4speed/1panel-dsh/server/backend/src/app"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
	"github.com/q4speed/1panel-dsh/server/backend/webui"
)

// The test browser reads only the most recent message in its private temp dir.
type browserMailbox struct{ codeFile string }

func (m browserMailbox) Send(_ context.Context, _, purpose, code string) error {
	if purpose == "admin_reset" {
		if _, err := os.Stat(m.codeFile + ".fail"); err == nil {
			return io.ErrClosedPipe
		}
	}
	return os.WriteFile(m.codeFile, []byte(code), 0600)
}

func TestDraftBrowser(t *testing.T) {
	box := newBrowserFixture(t)
	codePath := filepath.Join(t.TempDir(), "code")
	accounts := identity.New(box.TX, box.dir, system.Retention, func(context.Context) (service.Sender, error) {
		return browserMailbox{codePath}, nil
	})
	issued, e := accounts.Service.IssueRecovery(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	h, err := app.Router(app.Options{
		Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		ConsoleEntry: box.entry,
		Identity:     accounts,
		Assets:       webui.Assets(),
		Modules:      []httpx.Module{system.New(box.TX, box.dir, identity.CapSessions).Routes()},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(box.Console(h))
	defer server.Close()
	t.Setenv("DSH_TEST_CODE_FILE", codePath)
	box.password = issued.Password
	box.run(t, "accounts.mjs", server.URL)
}
