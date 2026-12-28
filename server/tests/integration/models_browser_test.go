//go:build dbverify && webui

package integration_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/q4speed/1panel-dsh/server/backend/src/app"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/transport"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
	"github.com/q4speed/1panel-dsh/server/backend/webui"
)

func TestDraftModelsBrowser(t *testing.T) {
	box := newBrowserFixture(t)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer browser-test-only" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/local/v1/models":
			io.WriteString(w, `{"data":[{"id":"local-model"},{"id":"second-model"}]}`)
		case "/local/v1/chat/completions":
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"OK"}}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer mock.Close()
	mod := models.New(box.TX, box.dir)
	mod.Service.Call = transport.Gateway{Client: mock.Client()}.Call
	h, err := app.Router(app.Options{
		Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		ConsoleEntry: box.entry,
		Identity:     identity.New(box.TX, box.dir, system.Retention, nil),
		Assets:       webui.Assets(),
		Modules:      []httpx.Module{mod.Routes()},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(box.Console(h))
	defer srv.Close()
	box.run(t, "models.mjs", srv.URL, mock.URL)
}
