package httpx

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// RevisionTag is the single strong ETag accepted by v1 write endpoints.
func RevisionTag(revision int64) string {
	return strconv.Quote(strconv.FormatInt(revision, 10))
}

// RequireRevision aborts the request and returns zero on a missing or invalid If-Match.
func RequireRevision(c *gin.Context) int64 {
	raw := c.GetHeader("If-Match")
	if raw == "" {
		Fail(c, http.StatusPreconditionRequired, "revision_required")
		return 0
	}
	text, err := strconv.Unquote(raw)
	n, parseErr := strconv.ParseInt(text, 10, 64)
	if err != nil || parseErr != nil || n < 1 || raw != RevisionTag(n) {
		Fail(c, http.StatusUnprocessableEntity, "validation_failed")
		return 0
	}
	return n
}
