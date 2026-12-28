package transport

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

func validDestination(c *gin.Context, purpose, email string) bool {
	if !domain.ValidEmail(email) {
		fail(c, domain.InvalidEmail)
		return false
	}
	if purpose != "reset" {
		fail(c, domain.Invalid)
		return false
	}
	return true
}

func (h *Handler) RequestCode(c *gin.Context) {
	var in struct {
		Purpose string `json:"purpose"`
		Email   string `json:"email"`
	}
	if !httpx.Decode(c, &in, "purpose", "email") {
		return
	}
	email := strings.TrimSpace(in.Email)
	if !validDestination(c, in.Purpose, email) {
		return
	}
	status, err := h.Service.RequestCode(c.Request.Context(), email, httpx.RequestID(c))
	if err != nil {
		fail(c, err)
		return
	}
	// In v1 "ok" means accepted. Only deliveryStatus=sent confirms sending.
	c.JSON(202, gin.H{"ok": true, "deliveryStatus": status})
}

func (h *Handler) ConfirmPassword(c *gin.Context) {
	var in struct {
		Purpose  string `json:"purpose"`
		Email    string `json:"email"`
		Code     string `json:"code"`
		Password string `json:"password"`
		Confirm  string `json:"confirmPassword"`
	}
	if !httpx.Decode(c, &in, "purpose", "email", "code", "password", "confirmPassword") {
		return
	}
	email := strings.TrimSpace(in.Email)
	if !validDestination(c, in.Purpose, email) {
		return
	}
	if err := h.Service.ConfirmPassword(c.Request.Context(), email, in.Code, in.Password, in.Confirm, httpx.RequestID(c)); err != nil {
		fail(c, err)
		return
	}
	success(c)
}

func (h *Handler) confirmAddress(c *gin.Context) {
	var in struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if !httpx.Decode(c, &in, "email", "code") {
		return
	}
	email := strings.TrimSpace(in.Email)
	if !domain.ValidEmail(email) {
		fail(c, domain.InvalidEmail)
		return
	}
	if err := h.Service.ConfirmAddress(c.Request.Context(), actor(c), email, in.Code); err != nil {
		fail(c, err)
		return
	}
	success(c)
}
