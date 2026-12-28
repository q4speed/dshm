package transport

import (
	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

func respondProfile(c *gin.Context, profile domain.Profile) {
	c.Header("Cache-Control", "no-store")
	c.Header("ETag", httpx.RevisionTag(profile.Revision))
	c.JSON(200, profile)
}

func (h *Handler) profile(c *gin.Context) {
	respondProfile(c, actor(c).Record.Profile())
}

func (h *Handler) profileCode(c *gin.Context) {
	var in struct {
		Email string `json:"email"`
	}
	if !httpx.Decode(c, &in, "email") {
		return
	}
	if err := h.Service.RequestProfileCode(c.Request.Context(), actor(c), in.Email); err != nil {
		fail(c, err)
		return
	}
	success(c)
}

func (h *Handler) updateProfile(c *gin.Context) {
	revision := httpx.RequireRevision(c)
	if revision == 0 {
		return
	}
	var in domain.ProfilePatch
	if !httpx.Decode(c, &in) {
		return
	}
	profile, err := h.Service.UpdateProfile(c.Request.Context(), actor(c), revision, in)
	if err != nil {
		fail(c, err)
		return
	}
	respondProfile(c, profile)
}

func (h *Handler) emailAvailability(c *gin.Context) {
	var in struct {
		Email string `json:"email"`
		Scope string `json:"scope"`
	}
	if !httpx.Decode(c, &in, "email", "scope") {
		return
	}
	available, err := h.Service.EmailAvailable(c.Request.Context(), actor(c), in.Scope, in.Email)
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"available": available})
}
