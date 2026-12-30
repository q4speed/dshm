//go:build dbverify

package integration_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/q4speed/1panel-dsh/server/backend/src/app"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/delivery/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools"
	"io"
	"log/slog"
	"net/http"
	"testing"
)

func TestDraftClientSync(t *testing.T) {
	tx := draftSchema(t)
	dir := t.TempDir()
	const pw = "LocalTest18345"
	if err := identity.NewInstaller(tx).Initialize(t.Context(), pw, pw); err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec("UPDATE accounts SET client_access=true WHERE login_name='admin'").Error; err != nil {
		t.Fatal(err)
	}
	if err := tools.New(tx, dir).Service.Seed(t.Context()); err != nil {
		t.Fatal(err)
	}
	mods, err := app.ManagedModules(tx, dir)
	if err != nil {
		t.Fatal(err)
	}
	h, err := app.Router(app.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Identity: identity.New(tx, dir, system.Retention, nil), Modules: mods})
	if err != nil {
		t.Fatal(err)
	}
	s := sessionTest{t, h, map[string]*http.Cookie{}}
	const root = "/api/v1/client/sync/"
	const url = root + "config"
	s.call("GET", url, nil, "", 401, nil)
	s.call("POST", consoleAPI+"sessions", login("admin", pw), "", 200, nil)
	s.call("GET", url, nil, "", 401, nil)
	s.call("POST", clientAPI+"sessions", login("admin", pw), "", 200, nil)
	get := func() (domain.Snapshot, string) {
		var raw json.RawMessage
		s.call("GET", url, nil, "", 200, &raw)
		var c domain.Snapshot
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		return c, hex.EncodeToString(sum[:])
	}
	first, d0 := get()
	if !first.Complete || len(first.Extensions) != 2 || len(first.Refs) != 0 {
		t.Fatal("unexpected initial catalog")
	}
	const admin = "/api/v1/admin/models/providers"
	const secret = "test-sync-only-1"
	model := body{"id": "demo", "input": []string{"text"}, "enabled": true}
	in := body{"providerKey": "gateway", "kind": "custom", "displayName": "Gateway", "enabled": true, "config": body{"api": "openai-completions", "baseURL": "https://gateway.example/v1", "models": []body{model}}, "keyAction": "replace", "apiKey": secret}
	var created body
	s.call("POST", admin, in, "", 201, &created)
	c, d1 := get()
	_, again := get()
	if len(c.Refs) != 1 || d1 == d0 || again != d1 {
		t.Fatal("unstable projection")
	}
	request := body{"sha256": d1, "refs": c.Refs}
	var result struct{ Values map[string]string }
	s.call("POST", root+"credentials", request, "no-header", 403, nil)
	s.call("POST", root+"credentials", body{"sha256": d1, "refs": []string{c.Refs[0], c.Refs[0]}}, "", 422, nil)
	s.call("POST", root+"credentials", request, "", 200, &result)
	if result.Values[c.Refs[0]] != secret {
		t.Fatal("wrong credential")
	}
	s.call("POST", root+"credentials", body{"sha256": d1, "refs": []string{"unknown"}}, "", 422, nil)
	s.call("POST", root+"receipts", body{"sha256": d1, "status": "applied"}, "", 200, nil)
	s.call("POST", root+"receipts", body{"sha256": d1, "status": "applied"}, "", 200, nil)
	var receipts int
	if err := tx.Raw("SELECT count(*) FROM audit_events WHERE module='sync' AND action='applied'").Row().Scan(&receipts); err != nil || receipts != 1 {
		t.Fatal("receipt not idempotent")
	}
	s.call("PATCH", admin+"/"+created["providerId"].(string), body{"enabled": false}, `"1"`, 200, nil)
	s.call("POST", root+"credentials", request, "", 409, nil)
	s.call("POST", root+"receipts", body{"sha256": d1, "status": "applied"}, "", 409, nil)
	next, _ := get()
	if len(next.Providers) != 0 || len(next.Refs) != 0 {
		t.Fatal("disabled data leaked")
	}
	const extensions = "/api/v1/admin/extensions/"
	connector := body{"nativeKey": "corp-docs", "displayName": "Docs", "description": "Demo", "config": body{"transport": "streamable-http", "url": "https://example.invalid/mcp", "auth": "token", "headers": body{"Authorization": "Bearer ${credential:T}", "X-API-Key": "${credential:A}"}, "credentialSources": body{"T": "admin", "A": "user"}}, "secrets": body{"T": "fake-corp-token"}}
	var x struct {
		ID string `json:"extensionId"`
	}
	s.call("POST", extensions+"connectors", connector, "", 200, &x)
	path := extensions + "items/" + x.ID
	s.call("PATCH", path, body{"enabled": true}, `"1"`, 200, nil)
	mixed, d2 := get()
	if len(mixed.Refs) != 1 {
		t.Fatal("personal credential in grant list")
	}
	s.call("POST", root+"credentials", body{"sha256": d2, "refs": mixed.Refs}, "", 200, &result)
	if result.Values[mixed.Refs[0]] != "fake-corp-token" {
		t.Fatal("bad MCP value")
	}
	connector["secrets"] = body{"T": "rotated"}
	s.call("PUT", extensions+"connectors/"+x.ID, connector, `"2"`, 200, nil)
	rotated, d3 := get()
	if d3 == d2 || len(rotated.Refs) != 1 || rotated.Refs[0] != mixed.Refs[0] {
		t.Fatal("unstable credential binding")
	}
	s.call("POST", root+"credentials", body{"sha256": d2, "refs": mixed.Refs}, "", 409, nil)
	s.call("POST", root+"credentials", body{"sha256": d3, "refs": rotated.Refs}, "", 200, &result)
	if result.Values[mixed.Refs[0]] != "rotated" {
		t.Fatal("stale MCP value")
	}
	s.call("DELETE", path, nil, `"3"`, 200, nil)
	s.call("POST", root+"credentials", body{"sha256": d3, "refs": rotated.Refs}, "", 409, nil)
	s.call("DELETE", clientAPI+"sessions/current", nil, "", 200, nil)
	s.call("GET", url, nil, "", 401, nil)
}
