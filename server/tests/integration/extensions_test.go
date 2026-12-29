//go:build dbverify

package integration_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"github.com/q4speed/1panel-dsh/server/backend/src/app"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestDraftExtensions(t *testing.T) {
	tx := draftSchema(t)
	ctx := t.Context()
	dir := t.TempDir()
	const pw = "TestOnly321"
	if e := identity.NewInstaller(tx).Initialize(ctx, pw, pw); e != nil {
		t.Fatal(e)
	}
	h := tools.New(tx, dir)
	svc := h.Service
	for range 2 {
		if e := svc.Seed(ctx); e != nil {
			t.Fatal(e)
		}
	}
	router, e := app.Router(app.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Identity: identity.New(tx, dir, system.Retention, nil), Modules: []httpx.Module{h.Routes()}})
	if e != nil {
		t.Fatal(e)
	}
	s := sessionTest{t, router, map[string]*http.Cookie{}}
	const base = "/api/v1/admin/extensions/"
	s.call("GET", base+"items", nil, "", 401, nil)
	s.call("POST", consoleAPI+"sessions", login("admin", pw), "", 200, nil)
	var list struct{ Items []domain.Item }
	s.call("GET", base+"items", nil, "", 200, &list)
	if len(list.Items) != 4 {
		t.Fatal("builtin seed")
	}
	for _, x := range list.Items {
		s.call("DELETE", base+"items/"+x.ID, nil, `"1"`, 409, nil)
		if x.Kind != "connector" {
			s.call("PATCH", base+"items/"+x.ID, body{"enabled": false}, `"1"`, 409, nil)
		}
	}
	const first = "test-only-321"
	const second = "test-only-654"
	m := domain.MCP{Transport: "streamable-http", URL: "https://example.invalid/mcp", Auth: "token", Headers: map[string]string{"Authorization": "Bearer $" + "{credential:T}", "X-API-Key": "$" + "{credential:A}"}, Sources: map[string]string{"T": "admin", "A": "admin"}}
	in := domain.Connector{Key: "corp-kb", Name: "KB", Description: "docs", Config: m, Inputs: map[string]string{"T": first, "A": second}}
	var result struct{ ExtensionID string }
	s.call("POST", base+"connectors", in, "", 200, &result)
	id := result.ExtensionID
	item := base + "items/" + id
	edit := base + "connectors/" + id
	var x domain.Item
	s.call("GET", item, nil, "", 200, &x)
	if len(x.Configured) != 2 || strings.Contains(string(x.Config), first) || x.Version != "1" || x.Enabled {
		t.Fatal("initial credential separation")
	}
	in.Key = "CORP_KB"
	s.call("POST", base+"connectors", in, "", 409, nil)
	in.Key = "corp-kb"
	in.Inputs = nil
	in.Description = "renamed"
	s.call("PUT", edit, in, `"1"`, 200, nil)
	s.call("PUT", edit, in, `"2"`, 200, nil)
	s.call("GET", item, nil, "", 200, &x)
	if x.Revision != 2 || x.Version != "1" {
		t.Fatalf("metadata %d %s", x.Revision, x.Version)
	}
	in.Config.URL = "https://elsewhere.invalid"
	s.call("PUT", edit, in, `"2"`, 422, nil)
	in.Config.URL = m.URL
	in.Inputs = map[string]string{"T": "changed-only"}
	s.call("PUT", edit, in, `"2"`, 200, nil)
	s.call("PATCH", item, body{"enabled": true}, `"2"`, 412, nil)
	s.call("PATCH", item, body{"enabled": true}, `"3"`, 200, nil)
	in.Inputs = nil
	svc.Probe = func(_ context.Context, _ string, h map[string]string) ([]string, error) {
		if h["Authorization"] != "Bearer changed-only" || h["X-API-Key"] != second {
			t.Fatal("wrong secret")
		}
		return []string{"ok"}, nil
	}
	s.call("POST", base+"tests?extensionId="+id, in, `"4"`, 200, nil)
	s.call("GET", item, nil, "", 200, &x)
	b, _ := json.Marshal(x)
	if strings.Contains(string(b), second) || x.Version != "2" || x.Revision != 4 {
		t.Fatal("test changed config or exposed credential")
	}
	in.Config.Sources["A"] = "user"
	s.call("PUT", edit, in, `"4"`, 200, nil)
	counts := func(secrets, rows int) {
		var a, b int
		e := tx.Raw(`SELECT (SELECT count(*) FROM managed_secrets WHERE owner_key=?),(SELECT count(*) FROM extension_versions WHERE extension_id=?)`, id, id).Row().Scan(&a, &b)
		if e != nil || a != secrets || b != rows {
			t.Fatalf("counts %v %d %d", e, a, b)
		}
	}
	counts(1, 1)
	s.call("DELETE", item, nil, `"5"`, 200, nil)
	counts(0, 0)
	s.call("GET", item, nil, "", 404, nil)
	actor := domain.Actor{ID: "admin", Request: strings.Repeat("a", 32)}
	skill := domain.Upload{Key: "test-doc", Kind: "skill", Version: "1.0.0", Folder: true, Files: map[string][]byte{"SKILL.md": []byte("---\nname: test-doc\ndescription: docs\n---\n# Title\nbody"), "notes/extra.md": []byte("notes")}}
	id, e = svc.Import(ctx, actor, "", 0, skill)
	if e != nil {
		t.Fatal(e)
	}
	skill.Folder = false
	delete(skill.Files, "notes/extra.md")
	skill.Version = "1.0.1"
	skill.Files["SKILL.md"] = append(skill.Files["SKILL.md"], '!')
	if _, e = svc.Import(ctx, actor, id, 1, skill); e != nil {
		t.Fatal(e)
	}
	x, e = svc.Get(ctx, id)
	if e != nil || x.Files["notes/extra.md"] != "notes" || x.Version != "1.0.1" {
		t.Fatalf("upgrade: %v", e)
	}
	counts(0, 2)
	if e = svc.Change(ctx, actor, id, 2, nil); e != nil {
		t.Fatal(e)
	}
	counts(0, 0)
}

func archive(t *testing.T, version string, deps bool) []byte {
	t.Helper()
	var b bytes.Buffer
	g := gzip.NewWriter(&b)
	w := tar.NewWriter(g)
	files := map[string]string{
		"package/package.json":     fmt.Sprintf(`{"name":"@test/notes","version":"%s","description":"导入测试","engines":{"dsh":">=0.2.0"},"dependencies":{"utils":"^1.0.0"},"dsh":{"bundle":{"patch":"./cordis.patch.yml"}}}`, version),
		"package/cordis.patch.yml": "[]",
	}
	if deps {
		files["package/node_modules/utils/package.json"] = `{"name":"utils","version":"1.1.0"}`
	}
	for name, v := range files {
		if e := w.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(v)), Typeflag: tar.TypeReg}); e != nil {
			t.Fatal(e)
		}
		if _, e := w.Write([]byte(v)); e != nil {
			t.Fatal(e)
		}
	}
	if w.Close() != nil || g.Close() != nil {
		t.Fatal("archive")
	}
	return b.Bytes()
}
func TestDraftExtensionPackages(t *testing.T) {
	tx := draftSchema(t)
	ctx := t.Context()
	dir := t.TempDir()
	svc := tools.New(tx, dir).Service
	a := domain.Actor{ID: "test", Request: strings.Repeat("b", 32)}
	u := domain.Upload{Key: "@test/notes", Version: "1.9.0", Kind: "plugin", Files: map[string][]byte{}}
	u.Files["notes.tgz"] = archive(t, u.Version, false)
	if _, e := svc.Import(ctx, a, "", 0, u); e != (domain.DependencyError{Name: "utils", Requirement: "^1.0.0"}) {
		t.Fatalf("unbundled dependencies %v", e)
	}
	u.Files["notes.tgz"] = archive(t, u.Version, true)
	id, e := svc.Import(ctx, a, "", 0, u)
	if e != nil {
		t.Fatal(e)
	}
	off := false
	if e := svc.Change(ctx, a, id, 1, &off); e != nil {
		t.Fatal(e)
	}
	if _, e := svc.Import(ctx, a, id, 2, u); e != domain.Failure("higher_version_required") {
		t.Fatalf("same version %v", e)
	}
	u.Version = "1.10.0"
	u.Files["notes.tgz"] = archive(t, u.Version, true)
	if _, e := svc.Import(ctx, a, id, 2, u); e != nil {
		t.Fatal(e)
	}
	x, e := svc.Get(ctx, id)
	if e != nil || x.Enabled || x.Version != u.Version || x.Revision != 3 {
		t.Fatalf("plugin upgrade: %v", e)
	}
	if e := svc.Change(ctx, a, id, 3, nil); e != nil {
		t.Fatal(e)
	}

	in := domain.Connector{Key: "local", Name: "local", Description: "stdio", Inputs: map[string]string{"API_KEY": "local-one"}, Config: domain.MCP{Transport: "stdio", Command: "node", Args: []string{}, Env: map[string]string{"API_KEY": "$" + "{credential:API_KEY}"}, Sources: map[string]string{"API_KEY": "admin"}}}
	id, e = svc.Save(ctx, a, "", 0, in)
	if e != nil {
		t.Fatal(e)
	}
	on := true
	if e := svc.Change(ctx, a, id, 1, &on); e != nil {
		t.Fatal(e)
	}
	in.Inputs = nil
	in.Config.Args = []string{"other.js"}
	if _, e = svc.Save(ctx, a, id, 2, in); e != domain.Failure("credential_required") {
		t.Fatalf("changed command: %v", e)
	}
	if e := svc.Change(ctx, a, id, 2, nil); e != nil {
		t.Fatal(e)
	}
}
