// Package transport owns only HTTP validation, cookies and representation.
package transport

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

type Handler struct{ Service *service.Service }

func actor(c *gin.Context) domain.Actor { return c.MustGet("identity.actor").(domain.Actor) }
func success(c *gin.Context)            { c.JSON(200, gin.H{"ok": true}) }

var fields = map[error]string{
	domain.ErrLoginName: "loginName", domain.ErrReserved: "loginName", domain.Conflict: "loginName",
	domain.ErrDisplayName: "displayName", domain.ErrMismatch: "confirmPassword", domain.ErrLetter: "password",
	domain.ErrDigit: "password", domain.ErrLength: "password", domain.Reused: "password", domain.InvalidEmail: "email",
	domain.EmailUsed: "email", domain.WrongPassword: "currentPassword", domain.InvalidCode: "code",
}

func fail(c *gin.Context, err error) {
	status := 422
	switch err {
	case domain.Unauthorized:
		status = 401
	case domain.Forbidden:
		status = 403
	case domain.NotFound:
		status = 404
	case domain.Conflict, domain.LastAdmin, domain.EmailUsed, domain.Inactive:
		status = 409
	case domain.Stale:
		status = 412
	case domain.CodeLimited, domain.CodeLocked:
		status = 429
	case domain.Delivery:
		status = 503
	case domain.LinkExpired, domain.Invalid:
	default:
		if fields[err] == "" {
			httpx.Fail(c, 500, "internal_error")
			return
		}
	}
	if field := fields[err]; field != "" {
		httpx.FailField(c, status, err.Error(), field, err.Error())
		return
	}
	httpx.Fail(c, status, err.Error())
}

func CheckWrite(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		return
	}
	if c.GetHeader("X-DSH-Request") != "1" || c.GetHeader("Sec-Fetch-Site") == "cross-site" {
		fail(c, domain.Forbidden)
		return
	}
	if raw := c.GetHeader("Origin"); raw != "" {
		u, e := url.Parse(raw)
		scheme := "https"
		if c.Request.TLS == nil {
			scheme = "http"
		}
		if e != nil || u.Scheme != scheme || !strings.EqualFold(u.Host, c.Request.Host) {
			fail(c, domain.Forbidden)
		}
	}
}
func (h *Handler) Guard(aud string) gin.HandlerFunc {
	return func(c *gin.Context) {
		CheckWrite(c)
		if c.IsAborted() {
			return
		}
		a, err := h.Service.Store.Authenticate(c.Request.Context(), readToken(c, aud, false), aud)
		if err != nil {
			fail(c, err)
			return
		}
		a.RequestID = httpx.RequestID(c)
		c.Set("identity.actor", a)
		c.Set("auth.actorId", a.Record.ID)
	}
}
func (h *Handler) Routes() httpx.Module {
	shared := []httpx.Endpoint{
		{Method: "GET", Path: "/sessions/current", Handler: h.current},
		{Method: "DELETE", Path: "/sessions/current", Handler: h.logout},
		{Method: "PUT", Path: "/password", Handler: h.change},
		{Method: "GET", Path: "/profile", Handler: h.profile},
		{Method: "PATCH", Path: "/profile", Handler: h.updateProfile},
		{Method: "POST", Path: "/profile/email-codes", Handler: h.profileCode},
		{Method: "POST", Path: "/email-availability", Handler: h.emailAvailability},
		{Method: "PUT", Path: "/email", Handler: h.email},
		{Method: "POST", Path: "/email-confirmations", Handler: h.confirmAddress},
	}
	return httpx.Module{Name: "identity", Admin: append(shared,
		httpx.Endpoint{Method: "GET", Path: "/accounts", Handler: h.list},
		httpx.Endpoint{Method: "POST", Path: "/accounts", Handler: h.mutate("create")},
		httpx.Endpoint{Method: "GET", Path: "/accounts/:accountId", Handler: h.detail},
		httpx.Endpoint{Method: "PATCH", Path: "/accounts/:accountId", Handler: h.mutate("update")},
		httpx.Endpoint{Method: "DELETE", Path: "/accounts/:accountId", Handler: h.mutate("delete")},
		httpx.Endpoint{Method: "POST", Path: "/accounts/:accountId/password-resets", Handler: h.mutate("reset_password.replace")},
		httpx.Endpoint{Method: "DELETE", Path: "/accounts/:accountId/client-sessions", Handler: h.mutate("sessions.revoke")},
		httpx.Endpoint{Method: "GET", Path: "/accounts/:accountId/password-resets/:deliveryId", Handler: h.resetDelivery},
	), Client: append(shared, httpx.Endpoint{Method: "GET", Path: "/events", Handler: h.events})}
}
