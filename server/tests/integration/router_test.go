package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/app"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

func TestIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var log bytes.Buffer
	assets := fstest.MapFS{
		"dist/portal/index.html":      {Data: []byte("portal")},
		"dist/console/console.html":   {Data: []byte("console")},
		"dist/console/assets/main.js": {Data: []byte("private")},
	}
	register := []httpx.Endpoint{{Method: "GET", Path: "/probe", Handler: func(c *gin.Context) { t.Fatal("protected handler called") }}}
	opts := app.Options{Assets: assets, ConsoleEntry: "/p-instance/", Log: slog.New(slog.NewJSONHandler(&log, nil)),
		Modules: []httpx.Module{{Name: "fixture", Admin: register, Client: register}},
		Ready:   func(context.Context) error { return errors.New("sensitive") }}
	for _, preview := range []bool{false, true} {
		opts.Preview = preview
		handler, err := app.Router(opts)
		if err != nil {
			t.Fatal(err)
		}
		status := http.StatusUnauthorized
		if preview {
			status = http.StatusOK
		}
		for path, want := range map[string]int{
			"/": 200, "/admin": 404, "/admin/": 404, "/console.html": 404, "/assets/main.js": 404, "/p-instance/": status, "/p-instance/assets/main.js": status,
			"/p-other/": 404, "/api/v1/health/live": 200, "/api/v1/health/ready": 503,
			"/api/v1/admin/fixture/probe": 401, "/api/v1/client/fixture/probe": 401,
		} {
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path+"?token=sensitive", nil))
			if res.Code != want {
				t.Errorf("%s status %d, want %d", path, res.Code, want)
			}
			id := res.Header().Get("X-Request-ID")
			if len(id) != 32 || strings.Contains(res.Body.String(), "sensitive") {
				t.Errorf("%s invalid response", path)
			}
			if path == "/" && res.Body.String() != "portal" {
				t.Error("public assets mixed")
			}
			if want >= 400 {
				var failure httpx.Failure
				if json.Unmarshal(res.Body.Bytes(), &failure) != nil || failure.Code == "" || failure.RequestID != id {
					t.Errorf("failure shape %s", path)
				}
			}
		}
	}
	if strings.Contains(log.String(), "sensitive") || strings.Contains(log.String(), "p-instance") {
		t.Fatal("private data in log")
	}
}
func TestDuplicateModule(t *testing.T) {
	_, err := app.Router(app.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Modules: []httpx.Module{{Name: "tools"}, {Name: "tools"}}})
	if err == nil {
		t.Error("duplicate module accepted")
	}
}

func TestInvalidRoutesRejectedBeforeServing(t *testing.T) {
	endpoint := func(path string) httpx.Endpoint {
		return httpx.Endpoint{Method: "GET", Path: path, Handler: func(*gin.Context) {}}
	}
	for _, routes := range [][]httpx.Endpoint{
		{endpoint("/../tools")},
		{endpoint("/list"), endpoint("/list")},
		{endpoint("/:id/name"), endpoint("/:other/list")},
	} {
		err := httpx.Mount(gin.New(), []httpx.Module{{Name: "fixture", Admin: routes}})
		if err == nil {
			t.Fatal("invalid route accepted")
		}
	}
}
