//go:build dbverify && webui

package integration_test

import (
	"encoding/json"
	"github.com/q4speed/1panel-dsh/server/backend/src/app"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/transport"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
	"github.com/q4speed/1panel-dsh/server/backend/webui"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDraftExtensionsBrowser(t *testing.T) {
	box := newBrowserFixture(t)
	mod := tools.New(box.TX, box.dir)
	mock := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-only-1122" {
			w.WriteHeader(401)
			return
		}
		if r.Method == "DELETE" {
			w.WriteHeader(204)
			return
		}
		var call struct{ Method string }
		if e := json.NewDecoder(r.Body).Decode(&call); e != nil {
			w.WriteHeader(400)
			return
		}
		if call.Method != "initialize" && (r.Header.Get("Mcp-Session-Id") != "temporary-session" || r.Header.Get("MCP-Protocol-Version") != "2025-06-18") {
			w.WriteHeader(400)
			return
		}
		switch call.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "temporary-session")
			io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","capabilities":{"tools":{}}}}`)
		case "notifications/initialized":
			w.WriteHeader(202)
		case "tools/list":
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "data: "+`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"docs_search"}]}}`+"\n\n")
		default:
			t.Error("unexpected MCP method")
			w.WriteHeader(400)
		}
	}))
	defer mock.Close()
	mod.Service.Probe = transport.Gateway{Client: mock.Client()}.Probe
	pkg := filepath.Join(box.dir, "test.tgz")
	if err := os.WriteFile(pkg, archive(t, "1.9.0", true), 0600); err != nil {
		t.Fatal(err)
	}
	if err := mod.Service.Seed(t.Context()); err != nil {
		t.Fatal(err)
	}
	h, err := app.Router(app.Options{
		Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		ConsoleEntry: box.entry,
		Identity:     identity.New(box.TX, box.dir, system.Retention, nil),
		Assets:       webui.Assets(), Modules: []httpx.Module{mod.Routes()},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(box.Console(h))
	defer srv.Close()
	box.run(t, "extensions.mjs", srv.URL, mock.URL, pkg)
}
