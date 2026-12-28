package transport

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

type Handler struct{ Service *service.Service }

func (h Handler) Routes() httpx.Module {
	return httpx.Module{Name: "models", Admin: []httpx.Endpoint{
		{Method: "GET", Path: "/catalog", Handler: func(c *gin.Context) { c.Data(200, "application/json", domain.Catalog) }},
		{Method: "GET", Path: "/providers", Handler: h.list},
		{Method: "GET", Path: "/providers/:providerId", Handler: h.provider},
		{Method: "POST", Path: "/providers", Handler: h.provider},
		{Method: "PUT", Path: "/providers/:providerId", Handler: h.provider},
		{Method: "PATCH", Path: "/providers/:providerId", Handler: h.provider},
		{Method: "DELETE", Path: "/providers/:providerId", Handler: h.provider},
		{Method: "POST", Path: "/discoveries", Handler: h.probe(false)},
		{Method: "POST", Path: "/tests", Handler: h.probe(true)},
	}}
}
func actor(c *gin.Context) domain.Actor {
	return domain.Actor{ID: c.GetString("auth.actorId"), Request: httpx.RequestID(c)}
}
func respond(c *gin.Context, value any, err error) {
	if err == nil {
		status := 200
		if p, ok := value.(domain.Provider); ok {
			c.Header("ETag", httpx.RevisionTag(p.Revision))
			if c.Request.Method == "POST" {
				status = 201
				c.Header("Location", "/api/v1/admin/models/providers/"+p.ID)
			}
		}
		c.JSON(status, value)
		return
	}
	var problem domain.Problem
	if !errors.As(err, &problem) {
		httpx.Fail(c, 500, "internal_error")
		return
	}
	status := 422
	switch problem.Code {
	case "not_found":
		status = 404
	case "provider_key_taken", "provider_not_ready":
		status = 409
	case "revision_conflict":
		status = 412
	case "credential_unavailable":
		status = 503
	case "upstream_timeout":
		status = 504
	case "upstream_auth", "upstream_rejected", "upstream_not_found", "upstream_rate_limit", "upstream_invalid", "upstream_unavailable":
		status = 502
	}
	if problem.Field != "" {
		httpx.FailField(c, status, problem.Code, problem.Field, problem.Code)
		return
	}
	httpx.Fail(c, status, problem.Code)
}
func (h Handler) list(c *gin.Context) {
	q, ok := httpx.ParseListQuery(c, "status", "sort")
	if !ok {
		return
	}
	f := domain.Filter{Page: q.Page, Size: q.PageSize, Keyword: q.Keyword, Status: q.Get("status"), Sort: q.Get("sort")}
	if !utf8.ValidString(f.Keyword) || strings.ContainsRune(f.Keyword, 0) || utf8.RuneCountInString(f.Keyword) > 512 ||
		(f.Status != "" && f.Status != "enabled" && f.Status != "disabled") || (f.Sort != "" && f.Sort != "asc" && f.Sort != "desc") {
		httpx.Fail(c, 422, "validation_failed")
		return
	}
	out, e := h.Service.Store.List(c.Request.Context(), f)
	respond(c, out, e)
}
func (h Handler) provider(c *gin.Context) {
	id := c.Param("providerId")
	ctx := c.Request.Context()
	a := actor(c)
	var rev int64
	if id != "" {
		if !domain.ValidID(id) {
			httpx.Fail(c, 422, "validation_failed")
			return
		}
		if c.Request.Method == "GET" {
			p, e := h.Service.Store.Get(ctx, id, false)
			respond(c, p, e)
			return
		}
		rev = httpx.RequireRevision(c)
		if rev == 0 {
			return
		}
	}
	switch c.Request.Method {
	case "DELETE":
		respond(c, gin.H{"ok": true}, h.Service.Delete(ctx, a, id, rev))
	case "PATCH":
		var state struct {
			Enabled bool `json:"enabled"`
		}
		if !httpx.Decode(c, &state, "enabled") {
			return
		}
		p, e := h.Service.Toggle(ctx, a, id, rev, state.Enabled)
		respond(c, p, e)
	default:
		var change domain.Change
		if !decode(c, &change) {
			return
		}
		p, e := h.Service.Save(ctx, a, id, rev, change)
		respond(c, p, e)
	}
}
func (h Handler) probe(test bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in domain.Probe
		if !decode(c, &in) {
			return
		}
		var rev int64
		if in.ProviderID != "" {
			rev = httpx.RequireRevision(c)
			if rev == 0 {
				return
			}
		}
		report, e := h.Service.Probe(c.Request.Context(), actor(c), in, rev, test)
		respond(c, report, e)
	}
}
