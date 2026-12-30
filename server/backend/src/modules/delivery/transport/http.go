package transport

import (
	"encoding/hex"
	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/delivery/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
	"net/http"
	"sync"
	"time"
)

type Handler struct {
	Source   domain.Source
	Download domain.Download
	Receipt  domain.Receipt
	mu       sync.Mutex
	changes  *notice
}

func (h *Handler) Routes() httpx.Module {
	return httpx.Module{Name: "sync", Client: []httpx.Endpoint{
		{Method: "GET", Path: "/config", Handler: h.config},
		{Method: "POST", Path: "/credentials", Handler: h.credentials},
		{Method: "GET", Path: "/artifacts/:extensionId/:versionId/:fileId", Handler: h.file},
		{Method: "GET", Path: "/events", Handler: h.events},
		{Method: "POST", Path: "/receipts", Handler: h.receipt},
	}}
}
func actor(c *gin.Context) string { return c.GetString("auth.actorId") }
func (h *Handler) load(c *gin.Context, q domain.Request) (domain.Batch, bool) {
	if actor(c) == "" {
		httpx.Fail(c, 401, "unauthorized")
		return domain.Batch{}, false
	}
	b, e := h.Source(c.Request.Context(), actor(c), q)
	switch e {
	case nil:
		return b, true
	case domain.Conflict:
		httpx.Fail(c, 409, "config_changed")
	case domain.Denied:
		httpx.Fail(c, 422, "invalid_refs")
	default:
		httpx.Fail(c, 503, "sync_unavailable")
	}
	return domain.Batch{}, false
}
func (h *Handler) config(c *gin.Context) {
	if b, ok := h.load(c, domain.Request{}); ok {
		c.Header("Cache-Control", "no-store")
		c.Data(200, "application/json", b.Config)
	}
}
func digestOK(v string) bool { _, err := hex.DecodeString(v); return len(v) == 64 && err == nil }
func (h *Handler) credentials(c *gin.Context) {
	var q domain.Request
	if !httpx.Decode(c, &q, "sha256", "refs") {
		return
	}
	if !digestOK(q.Digest) || q.Refs == nil {
		httpx.Fail(c, 422, "invalid_request")
		return
	}
	if b, ok := h.load(c, q); ok {
		c.Header("Cache-Control", "no-store")
		c.JSON(200, gin.H{"sha256": b.Digest, "values": b.Values})
	}
}
func (h *Handler) file(c *gin.Context) {
	b, err := h.Download(c.Request.Context(), c.Param("extensionId"), c.Param("versionId"), c.Param("fileId"))
	if err != nil {
		httpx.Fail(c, 404, "not_found")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Data(200, "application/octet-stream", b)
}
func (h *Handler) receipt(c *gin.Context) {
	var q struct {
		Digest string `json:"sha256"`
		Status string `json:"status"`
	}
	if !httpx.Decode(c, &q, "sha256", "status") {
		return
	}
	if !digestOK(q.Digest) || (q.Status != "blocked" && q.Status != "applied") {
		httpx.Fail(c, 422, "invalid_request")
		return
	}
	if q.Status == "applied" {
		if _, ok := h.load(c, domain.Request{Digest: q.Digest}); !ok {
			return
		}
	}
	cookie, _ := c.Cookie("dsh_client")
	if err := h.Receipt(c.Request.Context(), httpx.RequestID(c), actor(c), domain.Digest([]byte(cookie)), q.Digest, q.Status); err != nil {
		httpx.Fail(c, 503, "receipt_failed")
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

// Wake all subscribers only after successful console mutations. The stream contains
// no secrets or account data. New streams and missed hints always refetch.
func (h *Handler) Wrap(route httpx.Endpoint) httpx.Endpoint {
	if route.Method == http.MethodGet || route.Path == "/tests" || route.Path == "/discoveries" {
		return route
	}
	next := route.Handler
	route.Handler = func(c *gin.Context) {
		next(c)
		if c.Writer.Status()/100 == 2 {
			h.mu.Lock()
			if h.changes != nil {
				h.changes.target = c.Param("providerId") + c.Param("extensionId")
				close(h.changes.ready)
			}
			h.changes = &notice{ready: make(chan struct{})}
			h.mu.Unlock()
		}
	}
	return route
}

type notice struct {
	ready  chan struct{}
	target string
}

func (h *Handler) subscribe() *notice {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.changes == nil {
		h.changes = &notice{ready: make(chan struct{})}
	}
	return h.changes
}
func (h *Handler) events(c *gin.Context) {
	ch := h.subscribe()
	c.Header("X-Accel-Buffering", "no")
	send := func(name string) { c.SSEvent(name, "{}"); c.Writer.Flush() }
	send("connected")
	tick := time.NewTicker(12 * time.Second)
	defer tick.Stop()
	timeout := time.NewTimer(2 * time.Minute)
	defer timeout.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-timeout.C:
			return
		case <-ch.ready:
			target := ch.target
			ch = h.subscribe()
			if target != "" {
				c.SSEvent("invalidate", target)
				c.Writer.Flush()
			} else {
				send("changed")
			}
		case <-tick.C:
			send("heartbeat")
		}
	}
}
