//go:build dbverify

package integration_test

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/app"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
	"gorm.io/gorm"
)

type mailbox struct {
	sent, purposes, recipients []string
	failDelivery               bool
	resetGate                  <-chan struct{}
}

func (m *mailbox) Send(ctx context.Context, to, purpose, secret string) error {
	if purpose == "admin_reset" && m.resetGate != nil {
		select {
		case <-m.resetGate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if m.failDelivery {
		return domain.Delivery
	}
	m.sent = append(m.sent, secret)
	m.purposes = append(m.purposes, purpose)
	m.recipients = append(m.recipients, to)
	return nil
}

const consoleAPI = "/api/v1/admin/identity/"
const clientAPI = "/api/v1/client/identity/"
const publicAPI = "/api/v1/public/identity/"

type sessionTest struct {
	t       *testing.T
	h       http.Handler
	cookies map[string]*http.Cookie
}

func (s sessionTest) call(method, path string, body any, match string, want int, output any) {
	s.t.Helper()
	data := ""
	if body != nil {
		v, e := json.Marshal(body)
		if e != nil {
			s.t.Fatal(e)
		}
		data = string(v)
	}
	req := httptest.NewRequest(method, "https://test.local"+path, strings.NewReader(data))
	for _, c := range s.cookies {
		if strings.HasPrefix(path, c.Path) {
			req.AddCookie(c)
		}
	}
	req.Header.Set("Content-Type", "application/json")
	if match != "no-header" {
		req.Header.Set("X-DSH-Request", "1")
	}
	if match != "" {
		req.Header.Set("If-Match", match)
	}
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, req)
	if w.Code != want {
		var problem struct{ Code string }
		_ = json.Unmarshal(w.Body.Bytes(), &problem)
		s.t.Fatalf("%s %s got %d %s want %d", method, path, w.Code, problem.Code, want)
	}
	for _, c := range w.Result().Cookies() {
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
			s.t.Fatal("unsafe cookie")
		}
		if c.MaxAge < 0 {
			delete(s.cookies, c.Name)
		} else {
			s.cookies[c.Name] = c
		}
	}
	if output != nil {
		if err := json.Unmarshal(w.Body.Bytes(), output); err != nil {
			s.t.Fatal(err)
		}
	}
}

type body = map[string]any

func login(user, pw string) body { return body{"loginName": user, "password": pw, "rememberMe": true} }
func newPassword(pw string) body { return body{"password": pw, "confirmPassword": pw} }
func fixture(t *testing.T) (sessionTest, *mailbox) {
	return fixtureDB(t, draftSchema(t))
}
func fixtureDB(t *testing.T, tx *gorm.DB) (sessionTest, *mailbox) {
	gin.SetMode(gin.ReleaseMode)
	if e := identity.NewInstaller(tx).Initialize(t.Context(), "Example4827", "Example4827"); e != nil {
		t.Fatal(e)
	}
	m := &mailbox{}
	h, e := app.Router(app.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Identity: identity.New(tx, t.TempDir(), system.Retention, func(context.Context) (service.Sender, error) { return m, nil }), Modules: []httpx.Module{system.New(tx, t.TempDir(), identity.CapSessions).Routes()}})
	if e != nil {
		t.Fatal(e)
	}
	s := sessionTest{t, h, map[string]*http.Cookie{}}
	s.call("GET", consoleAPI+"accounts", nil, "", 401, nil)
	s.call("POST", consoleAPI+"sessions", login("admin", "Example4827"), "no-header", 403, nil)
	s.call("POST", consoleAPI+"sessions", login("admin", "Example4827"), "", 200, nil)
	if c := s.cookies["dsh_console"]; c == nil || c.MaxAge <= 0 {
		t.Fatal("missing remembered console cookie")
	}
	return s, m
}
func TestDraftLastEffectiveAdmin(t *testing.T) {
	s, _ := fixture(t)
	var me domain.Session
	s.call("GET", consoleAPI+"sessions/current", nil, "", 200, &me)
	admin := consoleAPI + "accounts/" + me.Account.ID
	check := func(filter string, sole bool) {
		t.Helper()
		var list domain.List
		s.call("GET", consoleAPI+"accounts?pageSize=1&"+filter, nil, "", 200, &list)
		id := list.Stats.SoleAdminID
		if (id != nil) != sole || (id != nil && *id != me.Account.ID) {
			t.Fatalf("unexpected sole admin for %s", filter)
		}
	}
	check("role=user", true)
	var second domain.Issued
	s.call("POST", consoleAPI+"accounts", body{"loginName": "second", "displayName": "第二位管理员", "role": "admin", "clientAccess": true}, "", 201, &second)
	check("keyword=second", true)
	for _, change := range []body{{"enabled": false}, {"role": "user"}} {
		var failure struct{ Code string }
		s.call("PATCH", admin, change, `"1"`, 409, &failure)
		if failure.Code != "last_admin" {
			t.Fatalf("unexpected refusal %s", failure.Code)
		}
	}
	s.call("POST", clientAPI+"sessions", login("second", second.Password), "", 200, nil)
	s.call("POST", clientAPI+"setup", newPassword("Second123"), "", 200, nil)
	check("keyword=admin", false)
	other := consoleAPI + "accounts/" + second.ID
	s.call("PATCH", other, body{"enabled": false}, `"2"`, 200, nil)
	check("enabled=false", true)
	s.call("PATCH", other, body{"enabled": true}, `"3"`, 200, nil)
	check("page=2", false)
	s.call("POST", other+"/password-resets", nil, `"4"`, 200, nil)
	check("role=admin", true)
}

func TestDraftAdminDeletion(t *testing.T) {
	first, _ := fixture(t)
	var me domain.Session
	first.call("GET", consoleAPI+"sessions/current", nil, "", 200, &me)
	admin := consoleAPI + "accounts/" + me.Account.ID
	first.call("DELETE", admin, nil, `"1"`, 403, nil)

	var issued domain.Issued
	first.call("POST", consoleAPI+"accounts", body{"loginName": "second", "displayName": "第二位管理员", "role": "admin", "clientAccess": true}, "", 201, &issued)
	second := sessionTest{t, first.h, map[string]*http.Cookie{}}
	second.call("POST", consoleAPI+"sessions", login("second", issued.Password), "", 200, nil)
	second.call("POST", consoleAPI+"setup", newPassword("Second123"), "", 200, nil)
	other := consoleAPI + "accounts/" + issued.ID

	// Neither account can delete itself, even if another administrator exists.
	first.call("DELETE", admin, nil, `"1"`, 403, nil)
	second.call("DELETE", other, nil, `"2"`, 403, nil)
	var before domain.List
	first.call("GET", consoleAPI+"accounts", nil, "", 200, &before)
	if before.Stats.SoleAdminID != nil || len(before.Items) != 2 {
		t.Fatal("expected two effective administrators")
	}

	// A stale request from the deleted administrator cannot remove the survivor.
	second.call("DELETE", admin, nil, `"1"`, 200, nil)
	first.call("DELETE", other, nil, `"2"`, 401, nil)
	second.call("DELETE", other, nil, `"2"`, 403, nil)
	var failure struct{ Code string }
	second.call("PATCH", other, body{"enabled": false}, `"2"`, 409, &failure)
	if failure.Code != "last_admin" {
		t.Fatalf("unexpected refusal %s", failure.Code)
	}
	var after domain.List
	second.call("GET", consoleAPI+"accounts", nil, "", 200, &after)
	if len(after.Items) != 1 || after.Stats.SoleAdminID == nil || *after.Stats.SoleAdminID != issued.ID {
		t.Fatal("the remaining administrator was not protected")
	}
}

func TestDraftLifecycle(t *testing.T) {
	s, m := fixture(t)
	var a domain.Session
	s.call("GET", consoleAPI+"sessions/current", nil, "", 200, &a)
	if a.Account == nil || a.Account.ID == "" {
		t.Fatal("missing principal")
	}
	admin := consoleAPI + "accounts/" + a.Account.ID
	s.call("PATCH", admin, body{"enabled": false}, `"1"`, 409, nil)
	s.call("POST", admin+"/password-resets", nil, `"1"`, 403, nil)
	var x domain.Issued
	create := body{"loginName": "Tester", "displayName": "测试", "role": "user", "clientAccess": true}
	s.call("POST", consoleAPI+"accounts", create, "", 201, &x)
	if x.LoginName != "tester" || x.Uses != 3 || time.Until(x.ExpiresAt) < 71*time.Hour || x.Password == "" {
		t.Fatal("invalid initial credential")
	}
	s.call("POST", consoleAPI+"accounts", create, "", 409, nil)
	create["password"] = "unwanted"
	s.call("POST", consoleAPI+"accounts", create, "", 422, nil)
	path := consoleAPI + "accounts/" + x.ID
	s.call("PATCH", path, body{"loginName": "new"}, `"1"`, 422, nil)
	s.call("PATCH", path, body{"displayName": "新人"}, `"2"`, 412, nil)
	s.call("PATCH", path, body{"displayName": "新人"}, `"1"`, 200, nil)
	var list domain.List
	s.call("GET", consoleAPI+"accounts?keyword=Tester&role=user&enabled=true&online=false&pageSize=10", nil, "", 200, &list)
	if len(list.Items) != 1 || list.Items[0].DisplayName != "新人" || list.Stats.Total != 2 {
		t.Fatal("filter or stats")
	}
	s.call("POST", clientAPI+"sessions", login(x.LoginName, "wrong"), "", 401, nil)
	for i := 2; i >= 0; i-- {
		var setup domain.Session
		s.call("POST", clientAPI+"sessions", login(x.LoginName, x.Password), "", 200, &setup)
		if setup.State != "setup" || setup.RemainingUses == nil || *setup.RemainingUses != i || setup.Account != nil {
			t.Fatal("invalid setup access")
		}
	}
	s.call("POST", clientAPI+"sessions", login(x.LoginName, x.Password), "", 401, nil)
	s.call("GET", clientAPI+"sessions/current", nil, "", 401, nil)
	s.call("POST", clientAPI+"setup", newPassword("tooShort"), "", 422, nil)
	s.call("POST", clientAPI+"setup", newPassword("Pass1234"), "", 200, nil)
	s.call("POST", clientAPI+"setup", newPassword("Pass1234"), "", 401, nil)
	if c := s.cookies["dsh_client"]; c == nil || c.MaxAge <= 0 || s.cookies["dsh_client_setup"] != nil {
		t.Fatal("expected persistent client session after setup")
	}
	s.call("GET", clientAPI+"sessions/current", nil, "", 200, nil)
	s.call("DELETE", path+"/client-sessions", nil, `"3"`, 200, nil)
	s.call("GET", clientAPI+"sessions/current", nil, "", 401, nil)
	s.call("POST", clientAPI+"sessions", login(x.LoginName, "Pass1234"), "", 200, nil)
	s.call("POST", path+"/password-resets", nil, `"3"`, 200, &x)
	if len(m.sent) != 0 || x.Uses != 1 || time.Until(x.ExpiresAt) > 25*time.Hour {
		t.Fatal("invalid reset")
	}
	s.call("GET", clientAPI+"sessions/current", nil, "", 401, nil)
	s.call("POST", clientAPI+"sessions", login(x.LoginName, "Pass1234"), "", 401, nil)
	s.call("POST", clientAPI+"sessions", login(x.LoginName, x.Password), "", 200, nil)
	s.call("POST", clientAPI+"sessions", login(x.LoginName, x.Password), "", 401, nil)
	s.call("POST", clientAPI+"setup", newPassword("Pass5678"), "", 200, nil)
	s.call("GET", clientAPI+"sessions/current", nil, "", 200, nil)
	s.call("PATCH", path, body{"enabled": false}, `"5"`, 200, nil)
	s.call("PATCH", path, body{"enabled": true}, `"6"`, 200, nil)
	s.call("GET", clientAPI+"sessions/current", nil, "", 401, nil)
	s.call("DELETE", path, nil, `"7"`, 200, nil)
	s.call("GET", path, nil, "", 404, nil)
	delete(create, "password")
	old := x.ID
	s.call("POST", consoleAPI+"accounts", create, "", 201, &x)
	if old == x.ID {
		t.Fatal("ID reused")
	}
}
func (s sessionTest) requestRecoveryCode(email string, want domain.CodeDelivery) {
	s.t.Helper()
	var result struct {
		OK             bool                `json:"ok"`
		DeliveryStatus domain.CodeDelivery `json:"deliveryStatus"`
	}
	s.call("POST", publicAPI+"email-codes", body{"email": email, "purpose": "reset"}, "", 202, &result)
	if !result.OK || result.DeliveryStatus != want {
		s.t.Fatalf("unexpected recovery result %v, want %s", result, want)
	}
}

func TestDraftEmail(t *testing.T) {
	s, m := fixture(t)
	var x domain.Issued
	s.call("POST", consoleAPI+"accounts", body{"loginName": "tester", "displayName": "测试", "email": "test@example.org", "role": "admin", "clientAccess": true}, "", 201, &x)
	if x.EmailSent || x.DeliveryID != "" || len(m.sent) != 0 || x.Uses != 3 || x.Password == "" {
		t.Fatal("expected an initial password without email")
	}
	recover := func() { s.call("POST", publicAPI+"recoveries", body{"loginName": "tester"}, "", 202, nil) }
	recover()
	s.requestRecoveryCode("  TEST@example.org  ", domain.CodeUnverified)
	confirm := newPassword("Another42")
	confirm["purpose"], confirm["email"], confirm["code"] = "setup", "test@example.org", "000000"
	s.call("POST", publicAPI+"email-codes", body{"purpose": "setup", "email": "test@example.org"}, "", 422, nil)
	s.call("POST", publicAPI+"password-confirmations", confirm, "", 422, nil)
	confirm["purpose"] = "reset"
	s.call("POST", publicAPI+"password-confirmations", confirm, "", 422, nil)
	verification := body{"email": "test@example.org", "code": "000000"}
	s.call("POST", clientAPI+"email-confirmations", verification, "", 401, nil)
	s.call("POST", clientAPI+"sessions", login("tester", x.Password), "", 200, nil)
	s.call("POST", clientAPI+"setup", newPassword("Another42"), "", 200, nil)
	var me domain.Session
	s.call("GET", clientAPI+"sessions/current", nil, "", 200, &me)
	recover()
	if len(m.sent) != 0 || me.Account.PendingHint == "" || me.Account.EmailHint != "" {
		t.Fatal("initial password change must not verify the email or enable recovery")
	}
	s.call("PUT", clientAPI+"email", body{"email": "test@example.org"}, "", 200, nil)
	if len(m.sent) != 1 || m.purposes[0] != "verify_code" || m.recipients[0] != "test@example.org" || len(m.sent[0]) != 6 || strings.Trim(m.sent[0], "0123456789") != "" {
		t.Fatal("expected user-requested six digit email code")
	}
	verification["code"] = m.sent[0]
	s.call("POST", clientAPI+"email-confirmations", verification, "", 200, nil)
	s.call("POST", clientAPI+"email-confirmations", verification, "", 422, nil)
	s.call("GET", clientAPI+"sessions/current", nil, "", 200, &me)
	if me.Account.PendingHint != "" || me.Account.EmailHint == "" {
		t.Fatal("email not verified")
	}
	s.call("POST", clientAPI+"sessions", login("tester", "Another42"), "", 200, nil)
	recover()
	if len(m.sent) != 2 {
		t.Fatal("no recovery email")
	}
	path := consoleAPI + "accounts/" + x.ID + "/password-resets"
	gate := make(chan struct{})
	m.resetGate = gate
	s.call("POST", path, nil, `"3"`, 200, &x)
	if x.Password == "" || x.DeliveryID == "" || x.Uses != 1 || time.Until(x.ExpiresAt) < 23*time.Hour || time.Until(x.ExpiresAt) > 24*time.Hour+time.Minute {
		t.Fatal("copyable password must be available before SMTP returns")
	}
	s.checkDelivery(path+"/"+x.DeliveryID, "pending")
	close(gate)
	s.checkDelivery(path+"/"+x.DeliveryID, "sent")
	if len(m.sent) != 3 || m.purposes[2] != "admin_reset" || m.recipients[2] != "test@example.org" || m.sent[2] != x.Password {
		t.Fatal("expected the same password at the verified address")
	}
	var admin domain.Session
	s.call("GET", consoleAPI+"sessions/current", nil, "", 200, &admin)
	s.call("GET", consoleAPI+"accounts/"+admin.Account.ID+"/password-resets/"+x.DeliveryID, nil, "", 404, nil)
	s.call("GET", path+"/invalid", nil, "", 422, nil)
	confirm["code"] = m.sent[1]
	s.call("POST", publicAPI+"password-confirmations", confirm, "", 422, nil)
	s.call("GET", clientAPI+"sessions/current", nil, "", 401, nil)
	recover()
	confirm["code"] = m.sent[3]
	s.call("POST", publicAPI+"password-confirmations", confirm, "", 200, nil)
	s.call("POST", clientAPI+"sessions", login("tester", "Another42"), "", 200, nil)
	// Even another authenticated administrator who knows the receipt ID
	// cannot query the issuing administrator's delivery status.
	other := sessionTest{t, s.h, map[string]*http.Cookie{}}
	other.call("GET", path+"/"+x.DeliveryID, nil, "", 401, nil)
	other.call("POST", consoleAPI+"sessions", login("tester", "Another42"), "", 200, nil)
	other.call("GET", path+"/"+x.DeliveryID, nil, "", 404, nil)
	s.checkDelivery(path+"/"+x.DeliveryID, "sent")
}

func (s sessionTest) checkDelivery(path, want string) {
	s.t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		var result map[string]any
		s.call("GET", path, nil, "", 200, &result)
		if len(result) != 1 {
			s.t.Fatal("delivery response must contain only status")
		}
		if result["status"] == want {
			return
		}
		if result["status"] != "pending" || time.Now().After(deadline) {
			s.t.Fatalf("unexpected delivery status, want %s", want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestDraftResetMailFailure(t *testing.T) {
	s, m := fixture(t)
	const email = "person@example.org"
	var x domain.Issued
	s.call("POST", consoleAPI+"accounts", body{"loginName": "person", "displayName": "测试", "email": email, "role": "user", "clientAccess": true}, "", 201, &x)
	path := consoleAPI + "accounts/" + x.ID + "/password-resets"
	s.call("POST", path, nil, `"1"`, 200, &x)
	if len(m.sent) != 0 || x.DeliveryID != "" || x.Password == "" {
		t.Fatal("pending address must not get a password")
	}
	s.call("POST", clientAPI+"sessions", login(x.LoginName, x.Password), "", 200, nil)
	s.call("POST", clientAPI+"setup", newPassword("Another42"), "", 200, nil)
	s.call("PUT", clientAPI+"email", body{"email": email}, "", 200, nil)
	s.call("POST", clientAPI+"email-confirmations", body{"email": email, "code": m.sent[0]}, "", 200, nil)
	m.failDelivery = true
	s.call("POST", path, nil, `"4"`, 200, &x)
	if x.Password == "" || x.DeliveryID == "" || x.Uses != 1 {
		t.Fatal("missing manual fallback")
	}
	s.checkDelivery(path+"/"+x.DeliveryID, "failed")
	s.call("GET", clientAPI+"sessions/current", nil, "", 401, nil)
	s.call("POST", clientAPI+"sessions", login(x.LoginName, "Another42"), "", 401, nil)
	s.call("POST", clientAPI+"sessions", login(x.LoginName, x.Password), "", 200, nil)
	s.call("POST", clientAPI+"sessions", login(x.LoginName, x.Password), "", 401, nil)
	s.call("POST", clientAPI+"setup", newPassword("Replacement42"), "", 200, nil)
	s.call("GET", clientAPI+"sessions/current", nil, "", 200, nil)
}

func TestDraftPendingVerification(t *testing.T) {
	tx := draftSchema(t)
	s, m := fixtureDB(t, tx)
	const email = "pending@example.org"
	var x domain.Issued
	s.call("POST", consoleAPI+"accounts", body{"loginName": "mailuser", "displayName": "测试", "email": email, "role": "user", "clientAccess": true}, "", 201, &x)
	path := consoleAPI + "accounts/" + x.ID + "/verification-emails"
	s.call("POST", path, nil, `"1"`, 404, nil)
	s.call("POST", clientAPI+"sessions", login("mailuser", x.Password), "", 200, nil)
	s.call("POST", clientAPI+"setup", newPassword("Example1234"), "", 200, nil)
	expire := func() {
		t.Helper()
		if r := tx.Exec(`UPDATE account_challenges SET issued_at=issued_at-interval '11 minutes', expires_at=expires_at-interval '11 minutes' WHERE account_id=? AND purpose='verify_link'`, x.ID); r.Error != nil || r.RowsAffected != 1 {
			t.Fatal("expected a verification challenge")
		}
	}
	if len(m.sent) != 0 {
		t.Fatal("verification must be user initiated")
	}
	s.call("PUT", clientAPI+"email", body{"email": email}, "", 200, nil)
	s.call("PUT", clientAPI+"email", body{"email": email}, "", 429, nil)
	expire()
	s.call("POST", clientAPI+"email-confirmations", body{"email": email, "code": m.sent[0]}, "", 422, nil)
	s.call("PUT", clientAPI+"email", body{"email": "other@example.org"}, "", 422, nil)
	s.call("PUT", clientAPI+"email", body{"email": strings.ToUpper(email)}, "", 200, nil)
	if len(m.sent) != 2 || m.purposes[0] != "verify_code" || m.purposes[1] != "verify_code" || m.recipients[1] != email {
		t.Fatal("resends must use only the pending email")
	}
	s.call("POST", clientAPI+"email-confirmations", body{"email": email, "code": m.sent[1]}, "", 200, nil)
	s.call("PUT", clientAPI+"email", body{"email": "other@example.org"}, "", 422, nil)
}

func TestDraftEmailOwnershipAndSearch(t *testing.T) {
	s, m := fixture(t)
	const original = "Member_1+work@Example.org"
	next := "transfer@" + strings.Repeat("a", 60) + "." + strings.Repeat("b", 60) + ".org"
	create := func(loginName, address string, want int, out any) {
		t.Helper()
		s.call("POST", consoleAPI+"accounts", body{"loginName": loginName, "displayName": "测试", "role": "user", "clientAccess": true, "email": address}, "", want, out)
	}
	assertTaken := func(address string) {
		t.Helper()
		var a, b struct{ Code string }
		before := len(m.sent)
		create("duplicate", "  "+strings.ToUpper(address)+" ", 409, &a)
		s.call("PUT", consoleAPI+"email", body{"currentPassword": "Example4827", "email": strings.ToLower(address)}, "", 409, &b)
		if a.Code != "email_taken" || b.Code != "email_taken" || len(m.sent) != before {
			t.Fatal("duplicate registration or change was not rejected before sending mail")
		}
	}
	var owner domain.Issued
	create("owner", " "+original+" ", 201, &owner)
	search := func(keyword, verified, pending string) {
		t.Helper()
		var result domain.List
		s.call("GET", consoleAPI+"accounts?role=user&enabled=true&keyword="+url.QueryEscape(keyword), nil, "", 200, &result)
		if result.Total != 1 || len(result.Items) != 1 || result.Items[0].ID != owner.ID || result.Items[0].Email != verified || result.Items[0].PendingEmail != pending || result.Stats.Total != 2 {
			t.Fatal("unexpected email search or list fields")
		}
	}
	search("  BER_1+WORK@ex  ", "", original)
	var none domain.List
	s.call("GET", consoleAPI+"accounts?keyword=%25", nil, "", 200, &none)
	if none.Total != 0 {
		t.Fatal("percent treated as a wildcard")
	}
	s.call("GET", consoleAPI+"accounts?keyword="+strings.Repeat("a", 255), nil, "", 422, nil)
	assertTaken(original)
	s.call("POST", clientAPI+"sessions", login(owner.LoginName, owner.Password), "", 200, nil)
	s.call("POST", clientAPI+"setup", newPassword("Verify1234"), "", 200, nil)
	verify := func(address string) {
		t.Helper()
		s.call("POST", clientAPI+"email-confirmations", body{"email": address, "code": m.sent[len(m.sent)-1]}, "", 200, nil)
	}
	s.call("PUT", clientAPI+"email", body{"email": original}, "", 200, nil)
	verify(original)
	search(strings.ToLower(original), original, "")
	assertTaken(original)
	s.call("PUT", clientAPI+"email", body{"currentPassword": "Verify1234", "email": next}, "", 200, nil)
	assertTaken(next)
	search(next, original, next)
	search("example.ORG", original, next)
	var detail domain.ManagedAccount
	s.call("GET", consoleAPI+"accounts/"+owner.ID, nil, "", 200, &detail)
	if detail.Email != original || detail.PendingEmail != next {
		t.Fatal("missing managed addresses")
	}
	var current struct{ Account domain.ManagedAccount }
	s.call("GET", clientAPI+"sessions/current", nil, "", 200, &current)
	if current.Account.Email != "" || current.Account.PendingEmail != "" || current.Account.EmailHint == "" || current.Account.PendingHint == "" {
		t.Fatal("session should contain only masked email hints")
	}
	verify(next)
	search(next, next, "")
	s.call("GET", consoleAPI+"accounts?keyword="+url.QueryEscape(original), nil, "", 200, &none)
	if none.Total != 0 {
		t.Fatal("previous address still searchable")
	}
	var replacement domain.Issued
	create("replacement", original, 201, &replacement)
	s.call("PATCH", consoleAPI+"accounts/"+replacement.ID, body{"enabled": false}, `"1"`, 200, nil)
	assertTaken(original)
	s.call("DELETE", consoleAPI+"accounts/"+replacement.ID, nil, `"2"`, 200, nil)
	create("reused", original, 201, nil)
}

func TestDraftRecovery(t *testing.T) {
	tx := draftSchema(t)
	const pw = "Example4827"
	if e := identity.NewInstaller(tx).Initialize(t.Context(), pw, pw); e != nil {
		t.Fatal(e)
	}
	handler := identity.New(tx, t.TempDir(), system.Retention, nil)
	h, e := app.Router(app.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Identity: handler})
	if e != nil {
		t.Fatal(e)
	}
	s := sessionTest{t, h, map[string]*http.Cookie{}}
	x, e := handler.Service.IssueRecovery(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	start := login("admin", x.Password)
	start["rememberMe"] = false
	s.call("POST", consoleAPI+"sessions", start, "", 200, nil)
	limited := s.cookies["dsh_console_setup"]
	s.call("GET", consoleAPI+"sessions/current", nil, "", 401, nil)
	s.call("POST", consoleAPI+"sessions", login("admin", x.Password), "", 401, nil)
	s.call("POST", consoleAPI+"setup", newPassword(pw), "", 422, nil)
	s.call("POST", consoleAPI+"setup", newPassword("Changed42"), "", 200, nil)
	if c := s.cookies["dsh_console"]; c == nil || c.MaxAge != 0 || limited == nil || limited.Value == c.Value || s.cookies["dsh_console_setup"] != nil {
		t.Fatal("expected rotated session cookie with rememberMe=false")
	}
	s.call("GET", consoleAPI+"sessions/current", nil, "", 200, nil)
	s.cookies["dsh_console_setup"] = limited
	s.call("POST", consoleAPI+"setup", newPassword("Again4567"), "", 401, nil)
	s.call("POST", consoleAPI+"sessions", login("admin", pw), "", 401, nil)
	s.call("POST", consoleAPI+"sessions", login("admin", "Changed42"), "", 200, nil)
}
func TestDraftOwnerAndAccess(t *testing.T) {
	s, m := fixture(t)
	var me domain.Session
	s.call("GET", consoleAPI+"sessions/current", nil, "", 200, &me)
	path := consoleAPI + "accounts/" + me.Account.ID
	s.call("PUT", consoleAPI+"email", body{"email": "tester@example.org", "currentPassword": "wrong"}, "", 422, nil)
	s.call("PUT", consoleAPI+"email", body{"email": "tester@example.org", "currentPassword": "Example4827"}, "", 200, nil)
	if len(m.sent) != 1 {
		t.Fatal("verification missing")
	}
	s.call("POST", consoleAPI+"email-confirmations", body{"email": "tester@example.org", "code": m.sent[0]}, "", 200, nil)
	s.call("GET", consoleAPI+"sessions/current", nil, "", 200, &me)
	if me.Account.EmailHint != "t***@example.org" {
		t.Fatal("verified email must be masked")
	}
	s.call("PUT", consoleAPI+"password", body{"currentPassword": "wrong", "password": "Changed42", "confirmPassword": "Changed42"}, "", 422, nil)
	s.call("PUT", consoleAPI+"password", body{"currentPassword": "Example4827", "password": "Changed42", "confirmPassword": "Changed42"}, "", 200, nil)
	s.call("GET", consoleAPI+"sessions/current", nil, "", 401, nil)
	s.call("POST", consoleAPI+"sessions", login("admin", "Changed42"), "", 200, nil)
	s.call("POST", clientAPI+"sessions", login("admin", "Changed42"), "", 401, nil)
	s.call("PATCH", path, body{"clientAccess": true}, `"4"`, 200, nil)
	s.call("POST", clientAPI+"sessions", login("admin", "Changed42"), "", 200, nil)
	s.call("PATCH", path, body{"clientAccess": false}, `"5"`, 200, nil)
	s.call("GET", clientAPI+"sessions/current", nil, "", 401, nil)
	s.call("PATCH", path, body{"mustChangePassword": true}, `"6"`, 200, nil)
	s.call("POST", consoleAPI+"sessions", login("admin", "Changed42"), "", 200, &me)
	if me.State != "setup" {
		t.Fatal("forced password change skipped")
	}
	s.call("POST", consoleAPI+"setup", newPassword("Next12345"), "", 200, nil)
	s.call("GET", consoleAPI+"sessions/current", nil, "", 200, nil)
	s.call("DELETE", consoleAPI+"sessions/current", nil, "", 200, nil)
	s.call("GET", consoleAPI+"sessions/current", nil, "", 401, nil)
}

func TestDraftEmailCodes(t *testing.T) {
	tx := draftSchema(t)
	s, m := fixtureDB(t, tx)
	const addr = "code@example.org"
	query := func(sql string) {
		t.Helper()
		if r := tx.Exec(sql); r.Error != nil || r.RowsAffected != 1 {
			t.Fatalf("cannot advance test clock %v", r.Error)
		}
	}
	send := func(want int) {
		t.Helper()
		s.call("PUT", consoleAPI+"email", body{"email": addr, "currentPassword": "Example4827"}, "", want, nil)
	}
	check := func(code string, want int) {
		t.Helper()
		s.call("POST", consoleAPI+"email-confirmations", body{"email": addr, "code": code}, "", want, nil)
	}
	wrong := func(code string) string {
		if code == "000000" {
			return "999999"
		}
		return "000000"
	}
	send(200)
	send(429)
	if len(m.sent) != 1 {
		t.Fatal("resend cooldown bypassed")
	}
	first := m.sent[0]
	for range 3 {
		check(wrong(first), 422)
	}
	query(`UPDATE account_challenges SET issued_at=issued_at-interval '61 seconds'`)
	send(200)
	second := m.sent[1]
	check(wrong(second), 422)
	check(wrong(second), 429)
	check(second, 422)
	send(429)
	s.call("GET", consoleAPI+"sessions/current", nil, "", 200, nil)
	query(`UPDATE account_challenges SET issued_at=issued_at-interval '12 minutes',expires_at=expires_at-interval '12 minutes',locked_until=clock_timestamp()-interval '1 second'`)
	send(200)
	check(m.sent[2], 200)
	check(m.sent[2], 422)
	s.requestRecoveryCode("unregistered@example.org", domain.CodeUnavailable)
	s.requestRecoveryCode(addr, domain.CodeSent)
	s.requestRecoveryCode(addr, domain.CodeThrottled)
	if len(m.sent) != 4 {
		t.Fatal("incorrect recipient or cooldown")
	}
	confirm := newPassword("Expires993")
	confirm["email"], confirm["purpose"], confirm["code"] = addr, "reset", m.sent[3]
	query(`UPDATE account_challenges SET issued_at=issued_at-interval '11 minutes',expires_at=expires_at-interval '11 minutes'`)
	s.call("POST", publicAPI+"password-confirmations", confirm, "", 422, nil)
	s.requestRecoveryCode(addr, domain.CodeSent)
	confirm["code"] = m.sent[4]
	s.call("POST", publicAPI+"password-confirmations", confirm, "", 200, nil)
	s.call("POST", publicAPI+"password-confirmations", confirm, "", 422, nil)
	s.call("GET", consoleAPI+"sessions/current", nil, "", 401, nil)
	s.call("POST", consoleAPI+"sessions", login("admin", "Expires993"), "", 200, nil)
}

func TestDraftRecoveryDelivery(t *testing.T) {
	tx := draftSchema(t)
	s, m := fixtureDB(t, tx)
	const email = "delivery@example.org"
	s.call("PUT", consoleAPI+"email", body{"email": email, "currentPassword": "Example4827"}, "", 200, nil)
	s.requestRecoveryCode(email, domain.CodeUnverified)
	s.call("POST", consoleAPI+"email-confirmations", body{"email": email, "code": m.sent[0]}, "", 200, nil)
	m.failDelivery = true
	s.requestRecoveryCode(email, domain.CodeFailed)
	var active int
	if err := tx.Raw(`SELECT count(*) FROM account_challenges WHERE purpose='reset_link' AND consumed_at IS NULL`).Row().Scan(&active); err != nil || active != 0 || len(m.sent) != 1 {
		t.Fatal("failed mail should not leave a usable reset code")
	}
	if err := tx.Exec("UPDATE accounts SET enabled=false WHERE email=?", email).Error; err != nil {
		t.Fatal(err)
	}
	s.requestRecoveryCode(email, domain.CodeUnavailable)
}

// Honor an outstanding pre-code email link only once. An unconfirmed
// replacement must not change the user's existing recovery address.
func TestDraftLegacyEmailAndReplacement(t *testing.T) {
	tx := draftSchema(t)
	s, m := fixtureDB(t, tx)
	const old = "old@example.org"
	const next = "new@example.org"
	const legacy = "ABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890abcdefg"
	verify := func(addr string) {
		s.call("PUT", consoleAPI+"email", body{"email": addr, "currentPassword": "Example4827"}, "", 200, nil)
	}
	verify(old)
	if r := tx.Exec(`UPDATE account_challenges SET is_code=false,secret_hash=?,expires_at=issued_at+interval '24 hours' WHERE purpose='verify_link'`, hex.EncodeToString(service.Digest(legacy))); r.Error != nil || r.RowsAffected != 1 {
		t.Fatal("legacy link fixture failed", r.Error)
	}
	s.call("POST", consoleAPI+"email-confirmations", body{"email": old, "code": m.sent[0]}, "", 422, nil)
	s.call("POST", publicAPI+"confirmations", body{"token": legacy}, "", 200, nil)
	s.call("POST", publicAPI+"confirmations", body{"token": legacy}, "", 422, nil)
	verify(next)
	s.requestRecoveryCode(next, domain.CodeUnverified)
	if len(m.sent) != 2 || m.recipients[1] != next || m.purposes[1] != "verify_code" {
		t.Fatal("expected only new address verification")
	}
	s.requestRecoveryCode(old, domain.CodeSent)
	if len(m.sent) != 3 {
		t.Fatal("old address must remain available until confirmation")
	}
	s.call("POST", consoleAPI+"email-confirmations", body{"email": next, "code": m.sent[1]}, "", 200, nil)
	confirm := newPassword("NoLongerValid84")
	confirm["purpose"], confirm["email"], confirm["code"] = "reset", old, m.sent[2]
	s.call("POST", publicAPI+"password-confirmations", confirm, "", 422, nil)
	s.requestRecoveryCode(old, domain.CodeUnavailable)
	if len(m.sent) != 3 {
		t.Fatal("old address still gets recovery codes")
	}
	s.requestRecoveryCode(next, domain.CodeSent)
	if len(m.sent) != 4 {
		t.Fatal("new address cannot receive recovery codes")
	}
}
