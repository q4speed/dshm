package transport

import (
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
	"io"
	"net/http"
	"strings"
)

type Handler struct{ Service *service.Service }

func (h Handler) Routes() httpx.Module {
	return httpx.Module{Name: "extensions", Admin: []httpx.Endpoint{
		{Method: "GET", Path: "/items", Handler: h.list},
		{Method: "GET", Path: "/items/:extensionId", Handler: h.get},
		{Method: "POST", Path: "/connectors", Handler: h.connector},
		{Method: "PUT", Path: "/connectors/:extensionId", Handler: h.connector},
		{Method: "POST", Path: "/tests", Handler: h.connector},
		{Method: "POST", Path: "/imports", Handler: h.upload},
		{Method: "PATCH", Path: "/items/:extensionId", Handler: h.change},
		{Method: "DELETE", Path: "/items/:extensionId", Handler: h.change},
	}}
}
func actor(c *gin.Context) domain.Actor {
	return domain.Actor{ID: c.GetString("auth.actorId"), Request: httpx.RequestID(c)}
}
func respond(c *gin.Context, v any, err error) {
	if err == nil {
		c.Header("Cache-Control", "no-store")
		if item, ok := v.(domain.Item); ok {
			c.Header("ETag", httpx.RevisionTag(item.Revision))
		}
		c.JSON(200, v)
		return
	}
	var dep domain.DependencyError
	if errors.As(err, &dep) {
		requirement := dep.Name
		if dep.Requirement != "" {
			requirement += "@" + dep.Requirement
		}
		httpx.FailField(c, 422, "dependency_missing", "dependencies/"+strings.ReplaceAll(strings.ReplaceAll(requirement, "~", "~0"), "/", "~1"), "dependency_missing")
		return
	}
	var code domain.Failure
	if !errors.As(err, &code) {
		httpx.Fail(c, 500, "internal_error")
		return
	}
	status := 422
	switch code {
	case domain.Conflict:
		status = 412
	case domain.Missing:
		status = 404
	case domain.Duplicate, domain.Protected, "higher_version_required":
		status = 409
	case domain.Credential, "asset_unavailable":
		status = 503
	case "probe_failed", "probe_auth", "probe_invalid":
		status = 502
	}
	httpx.Fail(c, status, string(code))
}
func decode(c *gin.Context, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	d.DisallowUnknownFields()
	if c.ContentType() != "application/json" || d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		httpx.Fail(c, 422, "validation_failed")
		return false
	}
	return true
}
func (h Handler) list(c *gin.Context) {
	items, e := h.Service.List(c.Request.Context())
	respond(c, gin.H{"items": items, "total": len(items)}, e)
}
func (h Handler) get(c *gin.Context) {
	x, e := h.Service.Get(c.Request.Context(), c.Param("extensionId"))
	respond(c, x, e)
}
func (h Handler) change(c *gin.Context) {
	rev := httpx.RequireRevision(c)
	if rev == 0 {
		return
	}
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if c.Request.Method == "PATCH" {
		if !decode(c, &input) {
			return
		}
		if input.Enabled == nil {
			httpx.Fail(c, 422, "validation_failed")
			return
		}
	}
	e := h.Service.Change(c.Request.Context(), actor(c), c.Param("extensionId"), rev, input.Enabled)
	respond(c, gin.H{"ok": true}, e)
}
func (h Handler) connector(c *gin.Context) {
	var in domain.Connector
	if !decode(c, &in) {
		return
	}
	id := c.Param("extensionId")
	test := strings.HasSuffix(c.FullPath(), "/tests")
	if test {
		id = c.Query("extensionId")
	}
	var rev int64
	if id != "" {
		rev = httpx.RequireRevision(c)
		if rev == 0 {
			return
		}
	}
	ctx := c.Request.Context()
	if test {
		names, e := h.Service.Test(ctx, actor(c), id, rev, in)
		requiresAuth := names == nil && in.Config.Auth == "oauth"
		if names == nil {
			names = []string{}
		}
		respond(c, gin.H{"tools": names, "authorizationRequired": requiresAuth}, e)
		return
	}
	result, e := h.Service.Save(ctx, actor(c), id, rev, in)
	respond(c, gin.H{"extensionId": result}, e)
}
func (h Handler) upload(c *gin.Context) {
	id := c.Query("extensionId")
	var rev int64
	if id != "" {
		rev = httpx.RequireRevision(c)
		if rev == 0 {
			return
		}
	}
	u := domain.Upload{Kind: c.Query("kind"), Key: c.Query("nativeKey"), Version: c.Query("version"), Folder: c.Query("folder") == "true", Files: map[string][]byte{}}
	max := int64(4 << 20)
	if u.Kind == "plugin" {
		max = 32 << 20
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, max+(256<<10))
	r, e := c.Request.MultipartReader()
	if e != nil {
		httpx.Fail(c, 422, "package_invalid")
		return
	}
	for {
		part, err := r.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil || len(u.Files) >= 200 {
			httpx.Fail(c, 422, "package_invalid")
			return
		}
		path := part.FormName()
		if _, dup := u.Files[path]; dup || !domain.PathOK(path) {
			httpx.Fail(c, 422, "package_invalid")
			return
		}
		data, err := io.ReadAll(io.LimitReader(part, max+1))
		max -= int64(len(data))
		if err != nil || max < 0 {
			httpx.Fail(c, 422, "package_invalid")
			return
		}
		u.Files[path] = data
	}
	result, err := h.Service.Import(c.Request.Context(), actor(c), id, rev, u)
	respond(c, gin.H{"extensionId": result}, err)
}
