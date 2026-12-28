package unit_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const project = "github.com/q4speed/1panel-dsh/server/"

// A row lists the only other layers of the same feature a package may import.
var dependencies = map[string][]string{
	"domain":     {},
	"service":    {"domain"},
	"transport":  {"domain", "service"},
	"repository": {"domain", "service"},
}

func forbidden(file, dep string) bool {
	const modules = "backend/src/modules/"
	const platform = "backend/src/platform/"
	local, internal := strings.CutPrefix(dep, project)
	if internal && (strings.HasPrefix(local, "scripts/") || strings.HasPrefix(local, "tests/")) {
		return true
	}
	if strings.HasPrefix(file, "backend/cmd/") {
		return internal && local != "backend/src/app"
	}
	if strings.HasPrefix(file, platform) {
		return internal && !strings.HasPrefix(local, platform)
	}
	if file == "backend/src/distribution" || strings.HasPrefix(file, "backend/src/distribution/") {
		return internal && !strings.HasPrefix(local, platform) && local != "backend/src/distribution" && !strings.HasPrefix(local, "backend/src/distribution/")
	}
	if !strings.HasPrefix(file, modules) {
		return false
	}
	feature, sub, _ := strings.Cut(strings.TrimPrefix(file, modules), "/")
	layer, _, _ := strings.Cut(sub, "/")
	if _, known := dependencies[layer]; layer != "" && !known {
		return true
	}
	if !internal {
		isSQL := dep == "database/sql" || strings.HasPrefix(dep, "gorm.io/") || strings.HasPrefix(dep, "github.com/jackc/pgx")
		isHTTP := dep == "net/http" || strings.HasPrefix(dep, "github.com/gin-gonic/")
		return (isSQL && layer != "repository" && layer != "") || (isHTTP && layer != "transport" && layer != "")
	}
	if strings.HasPrefix(local, platform) {
		switch layer {
		case "":
			return false
		case "transport":
			return local != platform+"httpx"
		case "repository":
			return local != platform+"database" && local != platform+"audit"
		default:
			return true
		}
	}
	target, same := strings.CutPrefix(local, modules+feature+"/")
	if !same {
		return true
	}
	if layer == "" {
		return false
	}
	targetLayer, _, _ := strings.Cut(target, "/")
	return layer != targetLayer && !slices.Contains(dependencies[layer], targetLayer)
}

func TestBackendImports(t *testing.T) {
	root := "../../backend"
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		file := strings.TrimPrefix(filepath.ToSlash(filepath.Dir(path)), "../../")
		if rel, ok := strings.CutPrefix(file, "backend/src/modules/"); ok {
			_, sub, nested := strings.Cut(rel, "/")
			layer, _, _ := strings.Cut(sub, "/")
			if !nested && d.Name() != "module.go" {
				t.Errorf("%s: only module.go belongs at the module root", path)
			} else if _, known := dependencies[layer]; nested && !known {
				t.Errorf("%s: unknown layer %q", path, layer)
			}
		}
		for _, imp := range src.Imports {
			dep, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if forbidden(file, dep) {
				t.Errorf("%s cannot import %s", path, dep)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestProhibitedDependencies(t *testing.T) {
	for _, pair := range [][2]string{
		{"backend/src/app", project + "scripts/dbdev"},
		{"backend/src/app", project + "tests/fixtures"},
		{"backend/src/modules/tools/misc", "time"},
		{"backend/src/distribution", project + "backend/src/distribution_private"},
		{"backend/src/modules/tools/service", "gorm.io/gorm"},
		{"backend/src/modules/tools/service", project + "backend/src/platform/audit"},
		{"backend/src/modules/tools/transport", "gorm.io/gorm"},
		{"backend/src/modules/tools/repository", "github.com/gin-gonic/gin"},
		{"backend/src/modules/tools/domain", project + "backend/src/modules/tools/service"},
		{"backend/src/modules/tools/transport", project + "backend/src/modules/tools/repository"},
		{"backend/src/modules/models", project + "backend/src/modules/identity/domain"},
		{"backend/src/platform/config", project + "backend/src/modules/tools"},
	} {
		if !forbidden(pair[0], pair[1]) {
			t.Errorf("unexpectedly allowed %v", pair)
		}
	}
}

func TestAllowedDependencies(t *testing.T) {
	for _, pair := range [][2]string{
		{"backend/src/modules/tools", project + "backend/src/modules/tools/repository"},
		{"backend/src/modules/tools/service", project + "backend/src/modules/tools/domain"},
		{"backend/src/modules/tools/transport", project + "backend/src/modules/tools/service"},
		{"backend/src/modules/tools/repository", "gorm.io/gorm"},
		{"backend/src/modules/tools/repository", project + "backend/src/platform/audit"},
		{"backend/src/modules/tools/domain", "time"},
	} {
		if forbidden(pair[0], pair[1]) {
			t.Errorf("unexpectedly blocked %v", pair)
		}
	}
}
