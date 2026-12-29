//go:build dbverify

package integration_test

import (
	"context"
	"encoding/json"
	"github.com/q4speed/1panel-dsh/server/backend/src/app"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestDraftModels(t *testing.T) {
	tx := draftSchema(t)
	dir := t.TempDir()
	const pw = "TestOnly321"
	if e := identity.NewInstaller(tx).Initialize(t.Context(), pw, pw); e != nil {
		t.Fatal(e)
	}
	mod := models.New(tx, dir)
	var calls int
	const secret = "not-a-real-key-345"
	mod.Service.Call = func(_ context.Context, p domain.Probe, k string) (domain.Report, error) {
		calls++
		if k != secret || p.Secret != "" {
			t.Fatal("unexpected credential")
		}
		if p.Model == "" {
			return domain.Report{Items: []string{"flash", "pro"}}, nil
		}
		return domain.Report{Elapsed: 123}, nil
	}
	h, e := app.Router(app.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Identity: identity.New(tx, dir, system.Retention, nil), Modules: []httpx.Module{mod.Routes()}})
	if e != nil {
		t.Fatal(e)
	}
	s := sessionTest{t, h, map[string]*http.Cookie{}}
	const base = "/api/v1/admin/models/"
	const path = base + "providers"
	s.call("GET", path, nil, "", 401, nil)
	s.call("POST", consoleAPI+"sessions", login("admin", pw), "", 200, nil)
	s.call("GET", base+"catalog", nil, "", 200, nil)
	s.call("GET", path+"?pageSize=0", nil, "", 422, nil)
	s.call("GET", path+"?keyword=flash", nil, "", 200, nil)
	row := func(id string) body { return body{"id": id, "input": []string{"text"}, "enabled": true} }
	m, n := row("flash"), row("pro")
	c := body{"api": "openai-completions", "baseURL": "https://gateway.example/v1", "models": []body{m, n}}
	in := body{"providerKey": "gateway", "kind": "custom", "displayName": "Gateway", "enabled": true, "config": c, "keyAction": "replace", "apiKey": secret}
	n["id"] = "flash"
	s.call("POST", path, in, "", 422, nil)
	n["id"] = "pro"
	m["uuid"] = "untrusted"
	s.call("POST", path, in, "", 422, nil)
	delete(m, "uuid")
	m["apiKey"] = secret
	s.call("POST", path, in, "", 422, nil)
	delete(m, "apiKey")
	var out domain.Provider
	s.call("POST", path, in, "", 201, &out)
	if !domain.ValidID(out.ID) || !out.HasKey || out.Revision != 1 || !out.Enabled || len(out.Config.Models) != 2 {
		t.Fatal("invalid persisted provider")
	}
	s.call("POST", path, in, "", 409, nil)
	id := out.ID
	target := path + "/" + id
	m["uuid"] = out.Config.Models[0].UUID
	n["uuid"] = out.Config.Models[1].UUID
	if !domain.ValidID(m["uuid"].(string)) || m["uuid"] == n["uuid"] {
		t.Fatal("model identities")
	}
	checkList := func(query string, enabled, total, count int) {
		t.Helper()
		var list domain.List
		s.call("GET", path+query, nil, "", 200, &list)
		if list.Total != total || list.Count != 1 || list.Enabled != enabled || list.Items == nil || len(list.Items) != count || len(list.Keys) != 1 || list.Keys[0] != "gateway" {
			t.Fatalf("filter %q: total=%d count=%d enabled=%d rows=%d keys=%v", query, list.Total, list.Count, list.Enabled, len(list.Items), list.Keys)
		}
	}
	checkList("?keyword=pro&status=enabled", 1, 1, 1)
	checkList("?keyword=missing", 1, 0, 0)
	checkList("?page=2&pageSize=1", 1, 1, 0)
	checkList("?status=disabled", 1, 0, 0)
	var raw body
	s.call("GET", target, nil, "", 200, &raw)
	b, _ := json.Marshal(raw)
	if strings.Contains(string(b), secret) || strings.Contains(string(b), "ciphertext") {
		t.Fatal("secret returned")
	}
	var payload, sealed []byte
	if err := tx.Raw("SELECT config,ciphertext FROM model_providers p JOIN managed_secrets s ON s.owner_key=p.id::text AND s.owner_type='model_provider' AND s.slot='api_key' WHERE p.id=?", id).Row().Scan(&payload, &sealed); err != nil || len(sealed) == 0 || strings.Contains(string(sealed), secret) || strings.Contains(string(payload), secret) {
		t.Fatal("plaintext storage", err)
	}
	probe := body{"providerId": id, "providerKey": "gateway", "kind": "custom", "api": c["api"], "baseURL": c["baseURL"], "keyAction": "keep"}
	s.call("POST", base+"discoveries", probe, `"1"`, 200, nil)
	probe["modelKey"] = "flash"
	s.call("POST", base+"tests", probe, `"1"`, 200, nil)
	probe["baseURL"] = "https://elsewhere.example/v1"
	s.call("POST", base+"tests", probe, `"1"`, 422, nil)
	if calls != 2 {
		t.Fatal("sent stored key to different endpoint")
	}
	in["keyAction"] = "keep"
	delete(in, "apiKey")
	c["baseURL"] = probe["baseURL"]
	s.call("PUT", target, in, `"1"`, 422, nil)
	c["baseURL"] = "https://gateway.example/v1"
	c["models"] = []body{n}
	s.call("PUT", target, in, `"1"`, 422, nil)
	c["models"] = []body{n, m}
	m["name"] = "Flash"
	n["enabled"] = false
	s.call("PUT", target, in, `"1"`, 200, &out)
	if out.Revision != 2 || out.Config.Models[0].UUID != n["uuid"] || !out.Enabled {
		t.Fatal("reorder lost identity")
	}
	s.call("PATCH", target, body{"enabled": false}, "", 428, nil)
	s.call("PATCH", target, body{"enabled": false}, `"1"`, 412, nil)
	s.call("PATCH", target, body{"enabled": false}, `"2"`, 200, nil)
	checkList("?status=enabled", 0, 0, 0)
	checkList("?status=disabled", 0, 1, 1)
	s.call("PATCH", target, body{"enabled": true}, `"3"`, 200, nil)
	m["enabled"] = false
	s.call("PUT", target, in, `"4"`, 200, &out)
	if out.Enabled || out.Revision != 5 {
		t.Fatal("last disabled model")
	}
	s.call("PATCH", target, body{"enabled": true}, `"5"`, 409, nil)
	in["keyAction"] = "clear"
	in["removedModelIds"] = []any{n["uuid"]}
	c["models"] = []body{m}
	m["enabled"] = true
	s.call("PUT", target, in, `"5"`, 200, &out)
	if !out.Enabled || out.HasKey || len(out.Config.Models) != 1 {
		t.Fatal("clear key")
	}
	s.call("DELETE", target, nil, `"6"`, 200, nil)
	s.call("GET", target, nil, "", 404, nil)
	var audited bool
	if e := tx.Raw(`SELECT count(*) FILTER (WHERE action='test' AND result='success')=1 AND count(*) FILTER (WHERE action='key.clear')=1 AND bool_and(changes::text NOT LIKE ? AND changes::text NOT LIKE ?) FROM audit_events WHERE module='models'`, "%"+secret+"%", "%gateway.example%").Row().Scan(&audited); e != nil || !audited {
		t.Fatal("audit", e)
	}
}
