//go:build dbverify

package integration_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/q4speed/1panel-dsh/server/backend/src/app"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system"
	settings "github.com/q4speed/1panel-dsh/server/backend/src/modules/system/domain"
	runtime "github.com/q4speed/1panel-dsh/server/backend/src/modules/system/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

const loginSettings = "/api/v1/admin/system/login-settings"
const mailSettings = "/api/v1/admin/system/mail-settings"

func TestDraftSettings(t *testing.T) {
	tx := draftSchema(t)
	const pw = "Settings985"
	if e := identity.NewInstaller(tx).Initialize(t.Context(), pw, pw); e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	module := system.New(tx, dir, identity.CapSessions)
	m := &mailbox{}
	var last settings.Mail
	module.Service.Relay = func(config settings.Mail) runtime.Sender { last = config; return m }
	h, e := app.Router(app.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Identity: identity.New(tx, t.TempDir(), system.Retention, func(ctx context.Context) (service.Sender, error) { return module.Service.Sender(ctx) }), Modules: []httpx.Module{module.Routes()}})
	if e != nil {
		t.Fatal(e)
	}
	s := sessionTest{t, h, map[string]*http.Cookie{}}
	s.call("GET", loginSettings, nil, "", 401, nil)
	s.call("GET", mailSettings, nil, "", 401, nil)
	s.call("POST", consoleAPI+"sessions", login("admin", pw), "", 200, nil)
	var l settings.LoginView
	s.call("GET", loginSettings, nil, "", 200, &l)
	if l.Days == nil || *l.Days != 30 || l.Revision != 1 {
		t.Fatal("default")
	}
	for _, v := range []any{0, -1, 1.1, "1e2", 2900001, nil} {
		s.call("PUT", loginSettings, body{"days": v, "permanent": false}, `"1"`, 422, nil)
	}
	s.call("PUT", loginSettings, body{"days": 7, "permanent": false}, `"1"`, 200, nil)
	s.call("PUT", loginSettings, body{"permanent": true}, `"1"`, 412, nil)
	s.call("PUT", loginSettings, body{"permanent": true}, `"2"`, 200, nil)
	var ok bool
	if err := tx.Raw("SELECT expires_at=signed_in_at+interval '168 hours' FROM account_sessions").Row().Scan(&ok); err != nil || !ok {
		t.Fatal("retention extended an existing session", err)
	}
	var loginResponse domain.Session
	s.call("POST", consoleAPI+"sessions", login("admin", pw), "", 200, &loginResponse)
	if loginResponse.ExpiresAt != nil {
		t.Fatal("permanent not applied")
	}
	var result body
	smtp := body{"host": "smtp.intra", "encryption": "STARTTLS", "sender": "from@example.org", "username": "test", "password": "test-only-password"}
	s.call("GET", mailSettings, nil, "", 200, &result)
	if result["port"] != float64(0) {
		t.Fatal("unconfigured SMTP should not suggest a port")
	}
	for _, port := range []any{nil, 0, -1, 65536, 2.5} {
		if port != nil {
			smtp["port"] = port
		}
		s.call("POST", mailSettings+"/test", smtp, `"1"`, 422, nil)
		s.call("PUT", mailSettings, smtp, `"1"`, 422, nil)
	}
	smtp["port"] = 2525
	s.call("POST", mailSettings+"/test", smtp, `"1"`, 200, nil)
	if len(m.sent) != 1 {
		t.Fatal("test email missing")
	}
	s.call("GET", mailSettings, nil, "", 200, &result)
	if result["host"] != "" || result["port"] != float64(0) || result["passwordSet"] != false {
		t.Fatal("test persisted draft")
	}
	s.call("PUT", mailSettings, smtp, `"1"`, 200, &result)
	if _, ok := result["password"]; ok || result["passwordSet"] != true || result["port"] != float64(2525) {
		t.Fatal("credential response")
	}
	delete(smtp, "password")
	smtp["host"] = "other.intra"
	s.call("POST", mailSettings+"/test", smtp, `"2"`, 422, nil)
	smtp["host"] = "smtp.intra"
	// Accept older forms but never use a site URL in account emails.
	smtp["publicUrl"] = "https://new.intra/"
	s.call("PUT", mailSettings, smtp, `"2"`, 200, nil)
	s.call("POST", consoleAPI+"accounts", body{"loginName": "person", "displayName": "测试", "email": "person@example.org", "role": "user", "clientAccess": true}, "", 201, nil)
	if len(m.sent) != 1 {
		t.Fatal("creation sent mail")
	}
	s.call("PUT", consoleAPI+"email", body{"email": "owner@example.org", "currentPassword": pw}, "", 200, nil)
	if len(m.sent) != 2 || last.Password != "test-only-password" || last.PublicURL != "" || len(m.sent[1]) != 6 {
		t.Fatal("live mail settings not applied")
	}
	if err := tx.Raw(`SELECT NOT EXISTS(SELECT FROM audit_events WHERE changes::text LIKE '%test-only-password%')
 AND NOT jsonb_exists(setting_value,'password') AND NOT jsonb_exists(setting_value,'publicUrl')
 AND setting_value::text NOT LIKE '%test-only-password%'
 AND NOT jsonb_exists(setting_value,'encryptedPassword')
 AND EXISTS(SELECT FROM managed_secrets WHERE owner_type='system_setting' AND owner_key='mail' AND slot='smtp_password'
 AND octet_length(ciphertext)>0 AND ciphertext<>convert_to('test-only-password','UTF8'))
 FROM system_settings WHERE setting_key='mail' `).Row().Scan(&ok); err != nil || !ok {
		t.Fatal("unexpected plaintext", err)
	}
	if err := tx.Exec(`UPDATE account_sessions SET signed_in_at=clock_timestamp()-interval '8 days'`).Error; err != nil {
		t.Fatal(err)
	}
	s.call("PUT", loginSettings, body{"permanent": false, "days": 7}, `"3"`, 200, nil)
	s.call("GET", consoleAPI+"sessions/current", nil, "", 401, nil)
}

func TestDraftSettingsDocuments(t *testing.T) {
	tx := draftSchema(t)
	ctx := t.Context()
	module := system.New(tx, t.TempDir(), identity.CapSessions)
	actor := settings.Actor{ID: "test-operator", Request: "0123456789abcdef0123456789abcdef"}
	if err := tx.Exec(`INSERT INTO system_settings (setting_key,setting_value,revision) VALUES
 ('login','{"permanent":false,"days":7,"future":{"flag":true}}',8),
 ('future','{"example":true}',4)`).Error; err != nil {
		t.Fatal(err)
	}
	mail := settings.Mail{Host: "smtp.intra", Port: 587, Encryption: "STARTTLS", Sender: "test@example.org", Username: "relay", Password: "test-only", PublicURL: "https://dsh.intra"}
	if _, err := module.Service.SaveMail(ctx, actor, 1, mail); err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`UPDATE system_settings SET setting_value=setting_value || '{"later":"keep","publicUrl":"https://legacy.intra"}'::jsonb WHERE setting_key='mail'`).Error; err != nil {
		t.Fatal(err)
	}
	old, err := module.Service.Store.Mail(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if old.PublicURL != "" || len(old.EncryptedPassword) == 0 {
		t.Fatal("legacy site URL must be ignored without losing the saved credential")
	}
	if _, err = module.Service.SaveLogin(ctx, actor, 8, settings.Login{Permanent: true}); err != nil {
		t.Fatal(err)
	}
	if days, err := system.Retention(tx); err != nil || days != 0 {
		t.Fatal("permanent retention not persisted", err)
	}
	mail.Username, mail.Password = "", ""
	if _, err = module.Service.SaveMail(ctx, actor, 2, mail); err != nil {
		t.Fatal(err)
	}
	if err = module.Service.Store.SaveMail(ctx, actor, old, old); err != settings.Stale {
		t.Fatal("stale document overwrite", err)
	}
	var valid bool
	err = tx.Raw(`SELECT count(*)=3 AND bool_and(CASE setting_key
 WHEN 'login' THEN revision=9 AND setting_value='{"permanent":true,"days":null,"future":{"flag":true}}'::jsonb
 WHEN 'mail' THEN revision=3 AND setting_value @> '{"later":"keep","username":""}'::jsonb AND NOT EXISTS(SELECT FROM managed_secrets WHERE owner_type='system_setting')
 WHEN 'future' THEN revision=4 AND setting_value='{"example":true}'::jsonb
 ELSE false END) FROM system_settings`).Row().Scan(&valid)
	if err != nil || !valid {
		t.Fatal("group revisions, secret cleanup or unknown fields changed", err)
	}
	if err = tx.Exec(`UPDATE system_settings SET setting_value='{"days":-1}' WHERE setting_key='login'`).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = system.Retention(tx); err == nil {
		t.Fatal("invalid stored policy must fail closed")
	}
}

func TestDraftDevelopmentMailSettings(t *testing.T) {
	tx := draftSchema(t)
	mod := system.New(tx, t.TempDir(), identity.CapSessions)
	ctx := t.Context()
	actor := settings.Actor{ID: "test-operator", Request: "0123456789abcdef0123456789abcdef"}
	inbox := &mailbox{}
	mod.Service.Mailpit = &runtime.Mailpit{Sender: inbox, TestRecipient: "dsh@dsh.test"}
	mod.Service.Relay = func(settings.Mail) runtime.Sender { t.Fatal("attempted delivery via saved SMTP"); return nil }
	input := settings.Mail{Host: "example.invalid", Port: 465, Encryption: "TLS", Sender: "dev@example.invalid", Username: "test", Password: "test-only"}
	saved, err := mod.Service.SaveMail(ctx, actor, 1, input)
	if err != nil || !saved.Mailpit || !saved.PasswordSet || saved.Password != "" || saved.Host != input.Host {
		t.Fatal("save failed", err)
	}
	got, err := mod.Service.Mail(ctx)
	if err != nil || got != saved {
		t.Fatal("read did not reflect saved configuration", err)
	}
	input.Password = ""
	if err = mod.Service.TestMail(ctx, actor, got.Revision, input); err != nil {
		t.Fatal(err)
	}
	sender, err := mod.Service.Sender(ctx)
	if err != nil || sender != inbox || len(inbox.sent) != 1 {
		t.Fatal("development mail routed incorrectly", err)
	}
	if _, err = mod.Service.SaveMail(ctx, actor, 1, input); err != settings.Stale {
		t.Fatal("lost concurrency checks")
	}
	input.Sender = "new@example.invalid"
	updated, err := mod.Service.SaveMail(ctx, actor, got.Revision, input)
	if err != nil || !updated.Mailpit || !updated.PasswordSet || updated.Revision != 3 {
		t.Fatal("saved secret or capture mode lost", err)
	}
	// Read without the development override, without opening any SMTP connection.
	mod.Service.Mailpit = nil
	normal, err := mod.Service.Mail(ctx)
	if err != nil || normal.Mailpit || normal.Mail != input || !normal.PasswordSet {
		t.Fatal("unexpected stored value", err)
	}
}
