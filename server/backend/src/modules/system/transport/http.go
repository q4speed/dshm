package transport

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

type Handler struct{ Service *service.Service }

func (h Handler) Routes() httpx.Module {
	return httpx.Module{Name: "system", Admin: []httpx.Endpoint{
		{Method: "GET", Path: "/login-settings", Handler: h.login},
		{Method: "PUT", Path: "/login-settings", Handler: h.login},
		{Method: "GET", Path: "/mail-settings", Handler: h.mail},
		{Method: "PUT", Path: "/mail-settings", Handler: h.mail},
		{Method: "POST", Path: "/mail-settings/test", Handler: h.mail},
	}}
}
func actor(c *gin.Context) domain.Actor {
	return domain.Actor{ID: c.GetString("auth.actorId"), Request: httpx.RequestID(c)}
}
func respond(c *gin.Context, out any, err error) {
	if field, ok := err.(domain.FieldError); ok {
		httpx.FailField(c, 422, "validation_failed", string(field), "invalid_value")
		return
	}
	switch err {
	case nil:
		c.JSON(200, out)
	case domain.Stale:
		httpx.Fail(c, 412, err.Error())
	case domain.Delivery:
		httpx.Fail(c, 503, err.Error())
	default:
		httpx.Fail(c, 500, "internal_error")
	}
}
func (h Handler) login(c *gin.Context) {
	ctx := c.Request.Context()
	if c.Request.Method == http.MethodGet {
		out, e := h.Service.Store.Login(ctx)
		respond(c, out, e)
		return
	}
	rev := httpx.RequireRevision(c)
	var m domain.Login
	if rev == 0 || !httpx.Decode(c, &m, "permanent") {
		return
	}
	out, e := h.Service.SaveLogin(ctx, actor(c), rev, m)
	respond(c, out, e)
}
func (h Handler) mail(c *gin.Context) {
	ctx := c.Request.Context()
	if c.Request.Method == http.MethodGet {
		out, e := h.Service.Mail(ctx)
		respond(c, out, e)
		return
	}
	rev := httpx.RequireRevision(c)
	var m domain.Mail
	if rev == 0 || !httpx.Decode(c, &m, "host", "port", "encryption", "sender", "username") {
		return
	}
	if c.Request.Method == http.MethodPost {
		e := h.Service.TestMail(ctx, actor(c), rev, m)
		respond(c, gin.H{"ok": true}, e)
		return
	}
	out, e := h.Service.SaveMail(ctx, actor(c), rev, m)
	respond(c, out, e)
}
