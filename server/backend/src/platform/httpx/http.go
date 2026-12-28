// Package httpx owns transport conventions. It has no business dependencies.
package httpx

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type Failure struct {
	Code      string `json:"code"`
	RequestID string `json:"requestId"`
}

func RequestID(c *gin.Context) string { return c.Writer.Header().Get("X-Request-ID") }

func Fail(c *gin.Context, status int, code string) {
	c.AbortWithStatusJSON(status, Failure{Code: code, RequestID: RequestID(c)})
}

func FailField(c *gin.Context, status int, code, field, reason string) {
	c.AbortWithStatusJSON(status, gin.H{
		"requestId":   RequestID(c),
		"code":        code,
		"fieldErrors": []gin.H{{"in": "body", "field": "/" + field, "code": reason}},
	})
}

func Middleware(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		var id [16]byte
		rand.Read(id[:])
		requestID := hex.EncodeToString(id[:])
		c.Header("X-Request-ID", requestID)
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Cache-Control", "no-store")
		defer func() {
			if recover() != nil {
				if !c.Writer.Written() {
					Fail(c, http.StatusInternalServerError, "internal_error")
				} else {
					c.Abort()
				}
				log.Error("handler panic", "request_id", requestID)
			}
			// Do not log request paths, headers, bodies or raw errors. They can contain credentials.
			log.Info("request", "request_id", requestID, "status", c.Writer.Status(), "elapsed_ms", time.Since(start).Milliseconds())
		}()
		c.Next()
	}
}

// Locked is the default for every protected group until real authentication is connected.
func Locked(c *gin.Context) { Fail(c, http.StatusUnauthorized, "unauthorized") }
