package httpx

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

// Modules declare handlers, never an engine or middleware chain. Only the application
// chooses a prefix and the authentication middleware that precedes every handler.
type Module struct {
	Name   string
	Admin  []Endpoint
	Client []Endpoint
}

type Endpoint struct {
	Method  string
	Path    string
	Handler gin.HandlerFunc
}

var (
	moduleName = regexp.MustCompile("^[a-z][a-z0-9-]*$")
	segment    = regexp.MustCompile("^(:[a-zA-Z][a-zA-Z0-9_]*|[a-z0-9][a-z0-9-]*)$")
)

func Mount(engine *gin.Engine, modules []Module) error {
	return MountWithAuth(engine, modules, Locked, Locked)
}
func MountWithAuth(engine *gin.Engine, modules []Module, admin, client gin.HandlerFunc) error {
	if admin == nil || client == nil {
		return fmt.Errorf("missing authorization guard")
	}
	seen := make(map[string]bool)
	for _, m := range modules {
		if !moduleName.MatchString(m.Name) || seen[m.Name] {
			return fmt.Errorf("invalid or duplicate module %q", m.Name)
		}
		seen[m.Name] = true
		if err := mountGroup(engine, "/api/v1/admin/"+m.Name, m.Admin, admin); err != nil {
			return err
		}
		if err := mountGroup(engine, "/api/v1/client/"+m.Name, m.Client, client); err != nil {
			return err
		}
	}
	return nil
}

func mountGroup(engine *gin.Engine, prefix string, routes []Endpoint, guard gin.HandlerFunc) error {
	group := engine.Group(prefix, guard)
	registered := make(map[string]bool)
	params := make(map[string]string)
	for _, r := range routes {
		switch r.Method {
		case "GET", "POST", "PUT", "PATCH", "DELETE":
		default:
			return fmt.Errorf("%s: invalid HTTP method %q", prefix, r.Method)
		}
		if r.Handler == nil || !strings.HasPrefix(r.Path, "/") {
			return fmt.Errorf("%s: missing handler or relative path", prefix)
		}
		// Parameter names at a shared Gin tree position must agree, even for different leaves.
		key := r.Method
		for _, s := range strings.Split(r.Path[1:], "/") {
			if !segment.MatchString(s) {
				return fmt.Errorf("%s: invalid endpoint %q", prefix, r.Path)
			}
			if s[0] == ':' {
				if previous, ok := params[key]; ok && previous != s {
					return fmt.Errorf("%s: conflicting parameters %s and %s", prefix, previous, s)
				}
				params[key] = s
			}
			key += "/" + s
		}
		if registered[key] {
			return fmt.Errorf("%s: duplicate endpoint %s", prefix, key)
		}
		registered[key] = true
		group.Handle(r.Method, r.Path, r.Handler)
	}
	return nil
}
