package transport

import (
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

func (h *Handler) list(c *gin.Context) {
	p, ok := httpx.ParseListQuery(c, "role", "enabled", "online", "sortBy", "sortOrder")
	if !ok {
		return
	}
	q := domain.Query{
		Page: p.Page, PageSize: p.PageSize, Keyword: p.Keyword,
		Role: p.Get("role"), Enabled: p.Get("enabled"), Online: p.Get("online"),
		SortBy: p.Default("sortBy", "createdAt"), SortOrder: p.Default("sortOrder", "desc"),
	}
	out, err := h.Service.Store.List(c.Request.Context(), q, h.Service.Presence.IDs())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, out)
}
func target(c *gin.Context) string {
	s := c.Param("accountId")
	id, e := uuid.Parse(s)
	if e != nil || s != id.String() {
		fail(c, domain.Invalid)
		return ""
	}
	return s
}
func (h *Handler) detail(c *gin.Context) {
	id := target(c)
	if id == "" {
		return
	}
	r, err := h.Service.Store.Detail(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	out := r.Managed()
	out.Online = slices.Contains(h.Service.Presence.IDs(), id)
	c.Header("ETag", httpx.RevisionTag(out.Revision))
	c.JSON(200, out)
}
func (h *Handler) mutate(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		m := domain.Mutation{Action: action}
		if action == "create" {
			if !httpx.Decode(c, &m.Create, "loginName", "displayName", "role", "clientAccess") {
				return
			}
		} else {
			m.ID = target(c)
			if m.ID == "" {
				return
			}
			m.Revision = httpx.RequireRevision(c)
			if m.Revision == 0 {
				return
			}
			if action == "update" {
				if !httpx.Decode(c, &m.Patch) {
					return
				}
			} else if c.Request.ContentLength != 0 {
				fail(c, domain.Invalid)
				return
			}
		}
		ctx := c.Request.Context()
		out, err := h.Service.Mutate(ctx, actor(c), m)
		if err != nil {
			fail(c, err)
			return
		}
		switch action {
		case "create":
			c.Header("Location", c.Request.URL.Path+"/"+out.ID)
			c.JSON(201, out)
		case "reset_password.replace":
			c.JSON(200, out)
		default:
			success(c)
		}
	}
}

func (h *Handler) resetDelivery(c *gin.Context) {
	id := target(c)
	if id == "" {
		return
	}
	key := c.Param("deliveryId")
	if parsed, err := uuid.Parse(key); err != nil || key != parsed.String() {
		fail(c, domain.Invalid)
		return
	}
	status := h.Service.ResetDelivery(actor(c).Record.ID, id, key)
	if status == "" {
		fail(c, domain.NotFound)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"status": status})
}
