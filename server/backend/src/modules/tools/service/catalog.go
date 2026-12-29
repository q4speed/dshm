package service

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/domain"
)

type Store interface {
	HasSecrets(context.Context) (bool, error)
	List(context.Context) ([]domain.Item, error)
	Get(context.Context, string, bool) (domain.Item, error)
	Write(context.Context, domain.Actor, domain.Item, string) error
	Exists(context.Context, string, string) (bool, error)
	Probe(context.Context, domain.Actor, string, string) error
}
type Vault interface {
	Seal(string, []byte) ([]byte, error)
	SealExisting(string, []byte) ([]byte, error)
	Open([]byte, []byte) (string, error)
}
type Service struct {
	Store Store
	Vault Vault
	Dir   string
	Probe func(context.Context, string, map[string]string) ([]string, error)
}

func (s Service) display(x *domain.Item, detail bool) error {
	if icon := x.Icon; icon != nil && icon.File != nil {
		b, err := s.read(x.ID, *icon.File)
		if err != nil {
			return err
		}
		icon.Src = encodeIcon(b)
		icon.File = nil
	}
	if detail && x.Kind == "skill" {
		x.Files = map[string]string{}
		for _, f := range x.Artifacts {
			b, err := s.read(x.ID, f)
			if err != nil {
				return err
			}
			x.Files[f.Path] = string(b)
		}
	}
	return nil
}
func (s Service) List(ctx context.Context) ([]domain.Item, error) {
	items, err := s.Store.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if err := s.display(&items[i], false); err != nil {
			return nil, err
		}
	}
	return items, nil
}
func (s Service) Get(ctx context.Context, id string) (domain.Item, error) {
	x, err := s.Store.Get(ctx, id, false)
	if err != nil {
		return x, err
	}
	return x, s.display(&x, true)
}
func (s Service) existing(ctx context.Context, id string, rev int64) (domain.Item, error) {
	x, err := s.Store.Get(ctx, id, true)
	if err == nil && x.Revision != rev {
		return x, domain.Conflict
	}
	return x, err
}
func (s Service) Change(ctx context.Context, a domain.Actor, id string, rev int64, enabled *bool) error {
	x, err := s.existing(ctx, id, rev)
	if err != nil {
		return err
	}
	if x.BuiltIn() && (enabled == nil || x.Kind != "connector") {
		return domain.Protected
	}
	if enabled == nil {
		if err = s.Store.Write(ctx, a, x, "delete"); err != nil {
			return err
		}
		return s.remove(x.ID)
	}
	if *enabled == x.Enabled {
		return nil
	}
	action := "disable"
	if *enabled {
		action = "enable"
		if x.Kind == "connector" {
			var m domain.MCP
			if json.Unmarshal(x.Config, &m) != nil {
				return domain.Invalid
			}
			if x.Origin == "builtin" && m.URL == defaultEndpoint {
				return domain.Failure("endpoint_required")
			}
			if _, err = s.resolve(x, m, nil, false); err != nil {
				return err
			}
		} else {
			for _, f := range x.Artifacts {
				if _, err = s.read(x.ID, f); err != nil {
					return err
				}
			}
		}
	}
	x.Enabled = *enabled
	return s.Store.Write(ctx, a, x, action)
}
func (s Service) commit(ctx context.Context, a domain.Actor, x domain.Item, action string, files []domain.Artifact) error {
	err := s.Store.Write(ctx, a, x, action)
	if err != nil {
		for _, f := range files {
			s.discard(x.ID, f)
		}
		if action == "seed" && errors.Is(err, domain.Duplicate) {
			return nil
		}
	}
	return err
}
