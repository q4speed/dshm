package domain

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"github.com/Masterminds/semver/v3"
	"io"
	"regexp"
	"strings"
)

var npmName = regexp.MustCompile(`^(?:@[a-z0-9][a-z0-9._~-]*/)?[a-z0-9][a-z0-9._~-]*$`)

type manifest struct {
	Name        string
	Version     string
	Description string
	DSH         struct {
		Bundle struct {
			Patch     json.RawMessage
			Platforms []string
		}
	}
	Engines              map[string]string
	Dependencies         map[string]string
	OptionalDependencies map[string]string
	PeerDependencies     map[string]string
	PeerDependenciesMeta map[string]struct{ Optional bool }
}

// Only inspect names and manifests. Never unpack package paths or run lifecycle scripts.
func inspect(b []byte) (map[string][]byte, error) {
	if len(b) > 32<<20 {
		return nil, Package
	}
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, Package
	}
	defer gz.Close()
	limit := &io.LimitedReader{R: gz, N: (64 << 20) + 1}
	r := tar.NewReader(limit)
	files := map[string][]byte{}
	for {
		h, e := r.Next()
		if e == io.EOF {
			break
		}
		if e != nil || len(files) > 10000 {
			return nil, Package
		}
		name := strings.TrimSuffix(h.Name, "/")
		if !PathOK(name) || name != "package" && !strings.HasPrefix(name, "package/") {
			return nil, Package
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		if _, dup := files[name]; dup || h.Typeflag != tar.TypeReg || h.Size < 0 || h.Size > 64<<20 {
			return nil, Package
		}
		files[name] = nil
		if strings.HasSuffix(name, "/package.json") {
			if h.Size > 512<<10 {
				return nil, Package
			}
			data, e := io.ReadAll(r)
			if e != nil {
				return nil, Package
			}
			files[name] = data
		}
	}
	rest, e := io.ReadAll(limit)
	if e != nil || limit.N == 0 || len(bytes.Trim(rest, "\x00")) != 0 {
		return nil, Package
	}
	return files, nil
}

type DependencyError struct{ Name, Requirement string }

func (DependencyError) Error() string { return "dependency_missing" }

var safeRange = regexp.MustCompile(`^[a-zA-Z0-9. ~^<>=|*+-]{1,128}$`)

func dependencyError(name, requirement string) error {
	if !safeRange.MatchString(requirement) {
		requirement = ""
	}
	return DependencyError{name, requirement}
}

// Required dependencies must resolve from bundled npm modules, including transitives.
func offline(files map[string][]byte, root string, m manifest, seen map[string]bool) error {
	if seen[root] {
		return nil
	}
	seen[root] = true
	if len(seen) > 1000 {
		return Package
	}
	deps := map[string]string{}
	for k, v := range m.Dependencies {
		if _, optional := m.OptionalDependencies[k]; !optional {
			deps[k] = v
		}
	}
	for k, v := range m.PeerDependencies {
		if !m.PeerDependenciesMeta[k].Optional {
			deps[k] = v
		}
	}
	for k, v := range deps {
		if !npmName.MatchString(k) {
			return Package
		}
		dir := root
		var child manifest
		for {
			key := dir + "/node_modules/" + k
			if raw, exists := files[key+"/package.json"]; exists {
				if json.Unmarshal(raw, &child) != nil || child.Name != k {
					return Package
				}
				ver, e := semver.StrictNewVersion(child.Version)
				constraint, ec := semver.NewConstraint(v)
				if e != nil || ec != nil || !constraint.Check(ver) {
					return dependencyError(k, v)
				}
				if err := offline(files, key, child, seen); err != nil {
					return err
				}
				break
			}
			i := strings.LastIndex(dir, "/node_modules/")
			if i < 0 {
				return dependencyError(k, v)
			}
			dir = dir[:i]
		}
	}
	return nil
}
func Plugin(data []byte) (Item, error) {
	var x Item
	files, err := inspect(data)
	if err != nil {
		return x, err
	}
	raw := files["package/package.json"]
	var m manifest
	if json.Unmarshal(raw, &m) != nil || !npmName.MatchString(m.Name) || len(m.Name) > 214 {
		return x, Package
	}
	if _, e := semver.StrictNewVersion(m.Version); e != nil {
		return x, Package
	}
	for _, key := range []string{"node", "dsh"} {
		if val, ok := m.Engines[key]; ok {
			if _, e := semver.NewConstraint(val); e != nil || strings.TrimSpace(val) == "" {
				return x, Package
			}
		}
	}
	var patches []string
	var path string
	patch := m.DSH.Bundle.Patch
	if json.Unmarshal(patch, &path) == nil {
		patches = []string{path}
	} else if json.Unmarshal(patch, &patches) != nil || len(patches) == 0 {
		return x, Package
	}
	for _, p := range patches {
		name := strings.TrimPrefix(p, "./")
		if _, ok := files["package/"+name]; !ok || !PathOK(name) {
			return x, Package
		}
	}
	for _, platform := range m.DSH.Bundle.Platforms {
		if platform == "" {
			return x, Package
		}
	}
	for _, deps := range []map[string]string{m.Dependencies, m.OptionalDependencies, m.PeerDependencies} {
		for k, v := range deps {
			if !npmName.MatchString(k) || strings.TrimSpace(v) == "" {
				return x, Package
			}
		}
	}
	if err := offline(files, "package", m, map[string]bool{}); err != nil {
		return x, err
	}
	x = New("plugin", "imported", m.Name)
	x.Name = m.Name
	x.Version = m.Version
	x.Description = strings.TrimSpace(m.Description)
	var config map[string]json.RawMessage
	if json.Unmarshal(raw, &config) != nil {
		return x, Package
	}
	summary := map[string]json.RawMessage{}
	for _, key := range []string{"dsh", "engines", "dependencies", "optionalDependencies", "peerDependencies", "peerDependenciesMeta"} {
		if v := config[key]; v != nil {
			summary[key] = v
		}
	}
	x.Config, err = json.Marshal(summary)
	return x, err
}
