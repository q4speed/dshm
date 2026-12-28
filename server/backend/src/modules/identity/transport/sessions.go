package transport

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

func cookieSpec(aud string, setup bool) (string, string) {
	name := "dsh_" + aud
	path := "/api/v1/admin/"
	if aud == "client" {
		path = "/api/v1/client/"
	}
	if setup {
		name += "_setup"
		path += "identity/setup"
	}
	return name, path
}
func readToken(c *gin.Context, aud string, setup bool) []byte {
	key, _ := cookieSpec(aud, setup)
	raw, _ := c.Cookie(key)
	return service.Digest(raw)
}
func cookie(c *gin.Context, aud string, setup bool, raw string, remember bool, expires *time.Time) {
	key, path := cookieSpec(aud, setup)
	x := &http.Cookie{Name: key, Value: raw, Path: path, HttpOnly: true, Secure: c.Request.TLS != nil, SameSite: http.SameSiteStrictMode}
	if raw == "" {
		x.MaxAge = -1
	} else if remember && !setup {
		x.MaxAge = 365 * 86400
		if expires != nil {
			x.MaxAge = min(x.MaxAge, max(1, int(time.Until(*expires).Seconds())))
		}
	}
	http.SetCookie(c.Writer, x)
}

type credentials struct {
	LoginName string `json:"loginName"`
	Password  string `json:"password"`
	Remember  bool   `json:"rememberMe"`
}
type password struct {
	Password string `json:"password"`
	Confirm  string `json:"confirmPassword"`
}

func (h *Handler) Login(aud string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in credentials
		if !httpx.Decode(c, &in, "loginName", "password", "rememberMe") {
			return
		}
		out, err := h.Service.Login(c.Request.Context(), in.LoginName, in.Password, aud, httpx.RequestID(c), in.Remember)
		if err != nil {
			fail(c, err)
			return
		}
		setup := out.State == "setup"
		cookie(c, aud, !setup, "", false, nil)
		cookie(c, aud, setup, out.Token, in.Remember, out.ExpiresAt)
		c.JSON(200, out)
	}
}
func (h *Handler) current(c *gin.Context) {
	a := actor(c)
	if a.Record.MustChangePassword {
		if err := h.Service.Store.Logout(c.Request.Context(), a); err != nil {
			fail(c, err)
			return
		}
		cookie(c, a.Audience, false, "", false, nil)
		fail(c, domain.Unauthorized)
		return
	}
	p := a.Record.Public()
	c.JSON(200, domain.Session{State: "active", Account: &p, ExpiresAt: a.Expires})
}
func (h *Handler) logout(c *gin.Context) {
	a := actor(c)
	if err := h.Service.Store.Logout(c.Request.Context(), a); err != nil {
		fail(c, err)
		return
	}
	cookie(c, a.Audience, false, "", false, nil)
	success(c)
}
func (h *Handler) Setup(aud string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in password
		if !httpx.Decode(c, &in, "password", "confirmPassword") {
			return
		}
		a := domain.Actor{Audience: aud, RequestID: httpx.RequestID(c)}
		out, err := h.Service.Setup(c.Request.Context(), a, readToken(c, aud, true), in.Password, in.Confirm)
		if err != nil {
			fail(c, err)
			return
		}
		cookie(c, aud, true, "", false, nil)
		cookie(c, aud, false, out.Token, out.Remember, out.ExpiresAt)
		success(c)
	}
}
func (h *Handler) change(c *gin.Context) {
	var in struct {
		Current  string `json:"currentPassword"`
		Password string `json:"password"`
		Confirm  string `json:"confirmPassword"`
	}
	if !httpx.Decode(c, &in, "currentPassword", "password", "confirmPassword") {
		return
	}
	a := actor(c)
	if err := h.Service.Change(c.Request.Context(), a, in.Current, in.Password, in.Confirm); err != nil {
		fail(c, err)
		return
	}
	cookie(c, a.Audience, false, "", false, nil)
	success(c)
}
func (h *Handler) email(c *gin.Context) {
	var in struct {
		Email   string `json:"email"`
		Current string `json:"currentPassword"`
	}
	if !httpx.Decode(c, &in, "email") {
		return
	}
	if err := h.Service.Email(c.Request.Context(), actor(c), in.Email, in.Current); err != nil {
		fail(c, err)
		return
	}
	success(c)
}
func (h *Handler) Recover(c *gin.Context) {
	var in struct {
		Name string `json:"loginName"`
	}
	if !httpx.Decode(c, &in, "loginName") {
		return
	}
	if !domain.ValidLogin(strings.TrimSpace(in.Name)) {
		fail(c, domain.ErrLoginName)
		return
	}
	h.Service.Recover(c.Request.Context(), in.Name, httpx.RequestID(c))
	c.JSON(202, gin.H{"ok": true})
}
func (h *Handler) Confirm(c *gin.Context) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
		Confirm  string `json:"confirmPassword"`
	}
	if !httpx.Decode(c, &in, "token") {
		return
	}
	if err := h.Service.Confirm(c.Request.Context(), in.Token, in.Password, in.Confirm, httpx.RequestID(c)); err != nil {
		fail(c, err)
		return
	}
	success(c)
}
func (h *Handler) events(c *gin.Context) {
	a := actor(c)
	ctx := c.Request.Context()
	stop, unsubscribe := h.Service.Presence.Subscribe(a.Record.ID)
	defer unsubscribe()
	pulse := time.NewTicker(15 * time.Second)
	defer pulse.Stop()
	var expiry <-chan time.Time
	if a.Expires != nil {
		timer := time.NewTimer(time.Until(*a.Expires))
		defer timer.Stop()
		expiry = timer.C
	}
	c.Header("X-Accel-Buffering", "no")
	send := func(name string) { c.SSEvent(name, "{}"); c.Writer.Flush() }
	for {
		if _, err := h.Service.Store.Authenticate(ctx, a.Digest, "client"); err != nil {
			send("revoked")
			return
		}
		send("heartbeat")
		select {
		case <-ctx.Done():
			return
		case <-stop:
			send("revoked")
			return
		case <-expiry:
			send("expired")
			return
		case <-pulse.C:
		}
	}
}
