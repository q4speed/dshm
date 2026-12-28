//go:build dbverify

package integration_test

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
)

func version(p domain.Profile) string { return strconv.Quote(strconv.FormatInt(p.Revision, 10)) }

func TestDraftProfile(t *testing.T) {
	s, m := fixture(t)
	const path = consoleAPI + "profile"
	const send = path + "/email-codes"
	const original = "primary@example.org"
	const next = "new@example.org"
	const password = "Example4827"
	anonymous := sessionTest{t, s.h, map[string]*http.Cookie{}}
	anonymous.call("GET", path, nil, "", 401, nil)
	anonymous.call("POST", send, body{"email": original}, "", 401, nil)
	anonymous.call("PATCH", path, body{"displayName": "test"}, `"1"`, 401, nil)
	var p domain.Profile
	s.call("GET", path, nil, "", 200, &p)
	if p.Email != "" || p.PendingEmail != "" || p.DisplayName == "" || p.Revision < 1 {
		t.Fatal("incorrect initial profile")
	}
	old := version(p)
	s.call("PATCH", path, body{"displayName": "new"}, "", 428, nil)
	for _, bad := range []body{{}, {"displayName": "   "}, {"displayName": "new", "role": "user"}, {"accountId": "other", "displayName": "new"}, {"loginName": "changed"}, {"email": "bad"}} {
		s.call("PATCH", path, bad, old, 422, nil)
	}
	s.call("PATCH", path, body{"displayName": "  林晓雨 ", "email": ""}, old, 200, &p)
	if p.DisplayName != "林晓雨" || p.Email != "" || len(m.sent) != 0 {
		t.Fatal("name only edit should not require or send email")
	}
	s.call("PATCH", path, body{"displayName": "stale"}, old, 412, nil)
	s.call("POST", send, body{"email": "invalid"}, "", 422, nil)
	s.call("POST", send, body{"email": original}, "", 200, nil)
	if len(m.sent) != 1 || m.recipients[0] != original {
		t.Fatal("missing profile verification code")
	}
	s.call("POST", send, body{"email": original}, "", 429, nil)
	unchanged := func() {
		t.Helper()
		var got domain.Profile
		s.call("GET", path, nil, "", 200, &got)
		if p != got {
			t.Fatal("partial profile write")
		}
	}
	unchanged()
	s.call("PATCH", path, body{"email": original, "code": m.sent[0]}, version(p), 422, nil)
	s.call("PATCH", path, body{"email": next, "displayName": "incorrect", "code": m.sent[0], "currentPassword": password}, version(p), 422, nil)
	unchanged()
	data := body{"email": original, "displayName": "林晓", "code": m.sent[0], "currentPassword": password}
	s.call("PATCH", path, data, version(p), 200, &p)
	if p.Email != original || p.PendingEmail != "" || p.DisplayName != "林晓" {
		t.Fatal("profile update failed")
	}
	s.call("POST", send, body{"email": " PRIMARY@EXAMPLE.ORG "}, "", 409, nil)
	s.call("PATCH", path, body{"displayName": "林雨", "email": ""}, version(p), 200, &p)
	if p.Email != original || p.DisplayName != "林雨" {
		t.Fatal("empty optional email removed verified address")
	}
	s.call("POST", send, body{"email": next}, "", 200, nil)
	unchanged()
	s.requestRecoveryCode(original, domain.CodeSent)
	s.requestRecoveryCode(next, domain.CodeUnavailable)
	change := body{"email": next, "code": m.sent[1], "displayName": "final", "currentPassword": "wrong"}
	s.call("PATCH", path, change, version(p), 422, nil)
	change["currentPassword"] = password
	change["code"] = "000000"
	if m.sent[1] == "000000" {
		change["code"] = "000001"
	}
	s.call("PATCH", path, change, version(p), 422, nil)
	unchanged()
	change["code"] = m.sent[1]
	s.call("PATCH", path, change, version(p), 200, &p)
	if p.Email != next || p.DisplayName != "final" {
		t.Fatal("address was not replaced")
	}
	s.requestRecoveryCode(original, domain.CodeUnavailable)
	s.requestRecoveryCode(next, domain.CodeSent)
	var me domain.Session
	s.call("GET", consoleAPI+"sessions/current", nil, "", 200, &me)
	if me.Account.DisplayName != p.DisplayName || me.Account.EmailHint == next || me.Account.EmailHint == "" {
		t.Fatal("session should keep only a masked address")
	}
}

func TestDraftProfilePending(t *testing.T) {
	s, m := fixture(t)
	const path = clientAPI + "profile"
	const send = path + "/email-codes"
	const pending = "first@example.org"
	var x domain.Issued
	s.call("POST", consoleAPI+"accounts", body{"loginName": "profileuser", "displayName": "user", "role": "user", "clientAccess": true, "email": pending}, "", 201, &x)
	s.call("POST", clientAPI+"sessions", login(x.LoginName, x.Password), "", 200, nil)
	s.call("GET", path, nil, "", 401, nil)
	s.call("POST", clientAPI+"setup", newPassword("Another42"), "", 200, nil)
	var p domain.Profile
	s.call("GET", path, nil, "", 200, &p)
	if p.Email != "" || p.PendingEmail != pending || p.DisplayName != "user" {
		t.Fatal("new owner should see pending address")
	}
	s.call("PATCH", path, body{"displayName": "only name"}, version(p), 200, &p)
	if p.PendingEmail != pending || len(m.sent) != 0 {
		t.Fatal("optional pending address must not block name edit")
	}
	s.call("POST", consoleAPI+"profile/email-codes", body{"email": pending}, "", 409, nil)
	s.call("POST", send, body{"email": pending}, "", 200, nil)
	proof := body{"email": pending, "code": m.sent[0]}
	s.call("POST", clientAPI+"email-confirmations", proof, "", 422, nil)
	s.call("PATCH", path, proof, version(p), 200, &p)
	if p.Email != pending || p.PendingEmail != "" {
		t.Fatal("initial pending address should not require password again")
	}
	m.failDelivery = true
	s.call("POST", send, body{"email": "other@example.org"}, "", 503, nil)
	var after domain.Profile
	s.call("GET", path, nil, "", 200, &after)
	if after != p {
		t.Fatal("failed mail changed profile")
	}
}

func TestDraftProfileAddressRace(t *testing.T) {
	s, m := fixture(t)
	const email = "free@example.org"
	const path = consoleAPI + "profile"
	var before, after domain.Profile
	s.call("GET", path, nil, "", 200, &before)
	s.call("POST", path+"/email-codes", body{"email": email}, "", 200, nil)
	// Requesting a code alone must not reserve the address. Another account
	// may take it before save, so the transaction must check again.
	s.call("POST", consoleAPI+"accounts", body{"loginName": "second", "displayName": "other", "role": "user", "clientAccess": true, "email": email}, "", 201, nil)
	s.call("PATCH", path, body{"displayName": "incorrect", "email": email, "code": m.sent[0], "currentPassword": "Example4827"}, version(before), 409, nil)
	s.call("GET", path, nil, "", 200, &after)
	if before != after {
		t.Fatal("address conflict must roll back both fields")
	}
}

func TestDraftProfileEmailAvailability(t *testing.T) {
	s, m := fixture(t)
	const path = consoleAPI + "email-availability"
	const send = consoleAPI + "profile/email-codes"
	const pending = "Pending@example.org"
	const duplicate = "  PENDING@EXAMPLE.ORG  "
	const verified = "used@example.org"
	availability := func(base, scope, email string, want bool) {
		t.Helper()
		var got map[string]any
		s.call("POST", base+"email-availability", body{"scope": scope, "email": email}, "", 200, &got)
		if len(got) != 1 || got["available"] != want {
			t.Fatal("incorrect or excessive email availability result")
		}
	}
	anon := sessionTest{t, s.h, map[string]*http.Cookie{}}
	anon.call("POST", path, body{"scope": "profile", "email": pending}, "", 401, nil)
	s.call("POST", path, body{"scope": "profile", "email": "bad"}, "", 422, nil)
	s.call("POST", path, body{"scope": "any", "email": pending}, "", 422, nil)
	s.call("POST", path, body{"scope": "profile", "email": pending, "accountId": "other"}, "", 422, nil)
	availability(consoleAPI, "create", pending, true)
	var x domain.Issued
	s.call("POST", consoleAPI+"accounts", body{"loginName": "takenuser", "displayName": "测试", "role": "user", "clientAccess": true, "email": pending}, "", 201, &x)
	blocked := func() {
		t.Helper()
		before := len(m.sent)
		availability(consoleAPI, "profile", duplicate, false)
		availability(consoleAPI, "create", duplicate, false)
		s.call("POST", send, body{"email": duplicate}, "", 409, nil)
		if len(m.sent) != before {
			t.Fatal("must not send to a reserved address")
		}
	}
	blocked()
	s.call("POST", clientAPI+"sessions", login(x.LoginName, x.Password), "", 200, nil)
	s.call("POST", clientAPI+"setup", newPassword("Testing123"), "", 200, nil)
	availability(clientAPI, "profile", duplicate, true)
	s.call("POST", clientAPI+"email-availability", body{"scope": "create", "email": pending}, "", 403, nil)
	s.call("POST", send, body{"email": verified}, "", 200, nil)
	s.call("PATCH", consoleAPI+"profile", body{"email": verified, "code": m.sent[0], "currentPassword": "Example4827"}, `"1"`, 200, nil)
	availability(consoleAPI, "profile", verified, true)
	availability(consoleAPI, "create", verified, false)
	availability(clientAPI, "profile", verified, false)
	s.call("POST", clientAPI+"profile/email-codes", body{"email": verified}, "", 409, nil)
	if len(m.sent) != 1 {
		t.Fatal("duplicate sent mail")
	}
	s.call("PATCH", consoleAPI+"accounts/"+x.ID, body{"enabled": false}, `"2"`, 200, nil)
	blocked()
	s.call("DELETE", consoleAPI+"accounts/"+x.ID, nil, `"3"`, 200, nil)
	availability(consoleAPI, "profile", duplicate, true)
}
