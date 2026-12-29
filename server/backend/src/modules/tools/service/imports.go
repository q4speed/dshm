package service

import (
	"context"
	"github.com/Masterminds/semver/v3"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/domain"
	"maps"
	"strings"
)

func (s Service) Import(ctx context.Context, a domain.Actor, id string, rev int64, u domain.Upload) (string, error) {
	var old, x domain.Item
	var err error
	action := "import"
	if id != "" {
		old, err = s.existing(ctx, id, rev)
		if err != nil {
			return "", err
		}
		if old.BuiltIn() {
			return "", domain.Protected
		}
		if old.Kind != u.Kind || old.Key != u.Key {
			return "", domain.Conflict
		}
		action = "upgrade"
	}
	switch u.Kind {
	case "skill":
		if !u.Folder {
			u.Files = maps.Clone(u.Files)
			if len(u.Files) != 1 || u.Files["SKILL.md"] == nil {
				return "", domain.Package
			}
			for _, f := range old.Artifacts {
				if f.Path == "SKILL.md" {
					continue
				}
				u.Files[f.Path], err = s.read(id, f)
				if err != nil {
					return "", err
				}
			}
		}
		x, err = domain.Skill(u.Files)
	case "plugin":
		if len(u.Files) != 1 || u.Folder {
			return "", domain.Package
		}
		for name, data := range u.Files {
			if !domain.PathOK(name) || strings.Contains(name, "/") || !strings.HasSuffix(name, ".tgz") && !strings.HasSuffix(name, ".tar.gz") {
				return "", domain.Package
			}
			x, err = domain.Plugin(data)
		}
	default:
		return "", domain.Invalid
	}
	if err != nil {
		return "", err
	}
	if x.Key != u.Key {
		return "", domain.Invalid
	}
	if id != "" {
		x.ID, x.Revision, x.Enabled, x.ClientRange = old.ID, old.Revision, old.Enabled, old.ClientRange
		prev, e := semver.StrictNewVersion(old.Version)
		if e != nil {
			return "", domain.Package
		}
		if x.Kind == "skill" {
			prevFiles := map[string]string{}
			nextFiles := map[string]string{}
			for _, f := range old.Artifacts {
				prevFiles[f.Path] = f.SHA256
			}
			for name, b := range u.Files {
				nextFiles[name] = digest(b)
			}
			if maps.Equal(prevFiles, nextFiles) {
				return id, nil
			}
			if x.Name == x.Key {
				x.Name = old.Name
			}
			x.Version = prev.IncPatch().String()
		} else {
			next, _ := semver.StrictNewVersion(x.Version)
			if !next.GreaterThan(prev) {
				return "", domain.Failure("higher_version_required")
			}
			x.Name = old.Name
		}
	} else if found, e := s.Store.Exists(ctx, u.Kind, u.Key); e != nil {
		return "", e
	} else if found {
		return "", domain.Duplicate
	}
	if u.Version != x.Version {
		return "", domain.Conflict
	}
	return x.ID, s.persist(ctx, a, x, action, u.Files)
}
func (s Service) persist(ctx context.Context, a domain.Actor, x domain.Item, action string, files map[string][]byte) error {
	for name, b := range files {
		role := "attachment"
		if name == "SKILL.md" {
			role = "entry"
		} else if x.Kind == "plugin" {
			role = "package"
		}
		f, err := s.put(x.ID, role, name, b)
		if err == nil {
			x.Artifacts = append(x.Artifacts, f)
			_, err = s.read(x.ID, f)
		}
		if err != nil {
			for _, prev := range x.Artifacts {
				s.discard(x.ID, prev)
			}
			return err
		}
	}
	return s.commit(ctx, a, x, action, x.Artifacts)
}
