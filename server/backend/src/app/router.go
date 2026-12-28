// Package app is the composition root. Only this layer assembles independent features.
package app

import (
	"bytes"
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/transport"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

type Options struct {
	Identity     *transport.Handler
	Log          *slog.Logger
	Ready        func(context.Context) error
	Modules      []httpx.Module
	Assets       fs.FS
	ConsoleEntry string
	Preview      bool
}

func Router(opts Options) (http.Handler, error) {
	router := gin.New()
	if err := router.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	router.RedirectTrailingSlash = false
	router.HandleMethodNotAllowed = true
	router.Use(httpx.Middleware(opts.Log))
	router.NoRoute(func(c *gin.Context) { httpx.Fail(c, 404, "not_found") })
	router.NoMethod(func(c *gin.Context) { httpx.Fail(c, 405, "method_not_allowed") })
	router.GET("/api/v1/health/live", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	router.GET("/api/v1/health/ready", func(c *gin.Context) {
		if opts.Ready != nil && opts.Ready(c.Request.Context()) != nil {
			httpx.Fail(c, 503, "unavailable")
			return
		}
		c.JSON(200, gin.H{"status": "ok"})
	})
	admin, client := httpx.Locked, httpx.Locked
	if h := opts.Identity; h != nil {
		for prefix, aud := range map[string]string{"admin": "console", "client": "client"} {
			g := router.Group("/api/v1/"+prefix+"/identity", transport.CheckWrite)
			g.POST("/sessions", h.Login(aud))
			g.POST("/setup", h.Setup(aud))
		}
		public := router.Group("/api/v1/public/identity", transport.CheckWrite)
		public.POST("/recoveries", h.Recover)
		public.POST("/email-codes", h.RequestCode)
		public.POST("/password-confirmations", h.ConfirmPassword)
		public.POST("/confirmations", h.Confirm)
		admin, client = h.Guard("console"), h.Guard("client")
		opts.Modules = append(opts.Modules, h.Routes())
	}
	if err := httpx.MountWithAuth(router, opts.Modules, admin, client); err != nil {
		return nil, err
	}
	if opts.Assets != nil {
		router.GET("/", page(opts.Assets, "dist/portal/index.html", false))
		router.GET("/assets/:file", asset(opts.Assets, "dist/portal/assets/"))
		if opts.ConsoleEntry != "" {
			group := router.Group(opts.ConsoleEntry)
			// A preview is allowed only in explicit loopback development mode.
			if !opts.Preview && opts.Identity == nil {
				group.Use(httpx.Locked)
			}
			group.GET("/", page(opts.Assets, "dist/console/console.html", opts.Identity == nil && opts.Preview))
			group.GET("/assets/:file", asset(opts.Assets, "dist/console/assets/"))
		}
	}
	return router, nil
}

func page(fsys fs.FS, filename string, preview bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		data, err := fs.ReadFile(fsys, filename)
		if err != nil {
			httpx.Fail(c, 503, "unavailable")
			return
		}
		if preview {
			data = bytes.Replace(data, []byte("<html"), []byte(`<html data-preview="true"`), 1)
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", data)
	}
}

func asset(fsys fs.FS, prefix string) gin.HandlerFunc {
	return func(c *gin.Context) {
		name := c.Param("file")
		if !fs.ValidPath(name) || strings.ContainsAny(name, "/\\") || strings.HasPrefix(name, ".") {
			httpx.Fail(c, 404, "not_found")
			return
		}
		data, err := fs.ReadFile(fsys, prefix+name)
		if err != nil {
			httpx.Fail(c, 404, "not_found")
			return
		}
		c.Header("Cache-Control", "private, max-age=31536000, immutable")
		http.ServeContent(c.Writer, c.Request, name, time.Time{}, bytes.NewReader(data))
	}
}
