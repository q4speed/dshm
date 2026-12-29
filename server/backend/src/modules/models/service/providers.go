package service

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/domain"
	"strings"
	"time"
	"unicode/utf8"
)

type Store interface {
	List(context.Context, domain.Filter) (domain.List, error)
	Get(context.Context, string, bool) (domain.Provider, error)
	Write(context.Context, domain.Actor, string, string, int64, func(domain.Provider) (domain.Provider, error)) (domain.Provider, error)
	Record(context.Context, domain.Actor, string, string, string, error) error
}
type Vault interface {
	Seal(string, []byte) ([]byte, error)
	SealExisting(string, []byte) ([]byte, error)
	Open([]byte, []byte) (string, error)
}
type ProbeFunc func(context.Context, domain.Probe, string) (domain.Report, error)
type Service struct {
	Store Store
	Vault Vault
	Call  ProbeFunc
}

const keyID = "models-v1"

func binding(p domain.Provider) []byte {
	return []byte(strings.Join([]string{"v1", "model_provider", keyID, p.ID, "api_key", p.SecretID, p.Config.API, p.Config.BaseURL}, "\x00"))
}

func (s Service) Save(ctx context.Context, a domain.Actor, id string, rev int64, in domain.Change) (domain.Provider, error) {
	action := "update"
	if id == "" {
		action = "create"
	}
	return s.Store.Write(ctx, a, action, id, rev, func(old domain.Provider) (domain.Provider, error) {
		p := old
		if id == "" {
			uid, err := uuid.NewV7()
			if err != nil {
				return p, err
			}
			p.ID = uid.String()
			p.Key = in.Key
			p.Kind = in.Kind
		} else if p.Key != in.Key || p.Kind != in.Kind {
			return p, domain.Invalid("providerKey")
		}
		p.Name = strings.TrimSpace(in.Name)
		if p.Kind == "catalog" {
			p.Name = domain.PresetName(p.Key)
		}
		p.Enabled = in.Enabled
		p.Config = in.Config
		if utf8.RuneCountInString(p.Name) > 128 {
			return p, domain.Invalid("displayName")
		}
		if err := domain.Endpoint(p.Kind, p.Key, p.Config.API, p.Config.BaseURL); err != nil {
			return p, err
		}
		if err := domain.KeyAction(in.KeyAction, in.Secret); err != nil {
			return p, err
		}
		if err := p.Config.Reconcile(old.Config.Models, in.Removed); err != nil {
			return p, err
		}
		switch in.KeyAction {
		case "replace":
			p.AuthMode = "apiKey"
			if !old.HasKey || p.Config.API != old.Config.API || p.Config.BaseURL != old.Config.BaseURL {
				sid, err := uuid.NewV7()
				if err != nil {
					return p, err
				}
				p.SecretID = sid.String()
			}
			seal := s.Vault.Seal
			if old.KeyInUse {
				seal = s.Vault.SealExisting
			}
			data, err := seal(in.Secret, binding(p))
			if err != nil {
				return p, domain.Unavailable
			}
			p.Cipher = data
			p.KeyID = keyID
			p.HasKey = true
		case "clear":
			p.SecretID = ""
			p.AuthMode = "apiKey"
			if p.Kind == "custom" {
				p.AuthMode = "none"
			}
			p.Cipher = nil
			p.KeyID = ""
			p.HasKey = false
		case "keep":
			if id == "" && p.Kind == "custom" {
				p.AuthMode = "none"
			}
			if old.AuthMode == "apiKey" && !old.HasKey && p.Enabled {
				return p, domain.MissingKey
			}
			if old.HasKey && p.Enabled {
				if old.KeyID != keyID {
					return p, domain.Unavailable
				}
				if _, err := s.Vault.Open(old.Cipher, binding(old)); err != nil {
					return p, domain.Unavailable
				}
			}
			if old.HasKey && (p.Config.BaseURL != old.Config.BaseURL || p.Config.API != old.Config.API) {
				return p, domain.Changed
			}
		}
		if p.Kind == "catalog" && !p.HasKey && (id == "" || !old.HasKey && p.Enabled) {
			return p, domain.MissingKey
		}
		if !p.CanEnable() {
			p.Enabled = false
		}
		return p, nil
	})
}

func (s Service) Toggle(ctx context.Context, a domain.Actor, id string, rev int64, on bool) (domain.Provider, error) {
	action := "disable"
	if on {
		action = "enable"
	}
	return s.Store.Write(ctx, a, action, id, rev, func(p domain.Provider) (domain.Provider, error) {
		if on && !p.CanEnable() {
			return p, domain.Failure("provider_not_ready")
		}
		if on && p.HasKey {
			if p.KeyID != keyID {
				return p, domain.Unavailable
			}
			if _, err := s.Vault.Open(p.Cipher, binding(p)); err != nil {
				return p, domain.Unavailable
			}
		}
		p.Enabled = on
		return p, nil
	})
}
func (s Service) Delete(ctx context.Context, a domain.Actor, id string, rev int64) error {
	_, err := s.Store.Write(ctx, a, "delete", id, rev, nil)
	return err
}

// Probe uses a short read before the network call. A stored key is bound to
// the exact provider and endpoint; switching the address requires a new key.
func (s Service) Probe(ctx context.Context, a domain.Actor, in domain.Probe, rev int64, test bool) (report domain.Report, err error) {
	resource, action, target := "model_provider", "models.discover", ""
	if test {
		resource = "model"
		action = "test"
	}
	defer func() {
		c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if e := s.Store.Record(c, a, resource, target, action, err); e != nil {
			err = errors.New("audit failed")
		}
	}()
	if test && !domain.ValidModelKey(in.Model) || !test && in.Model != "" {
		return report, domain.Invalid("modelKey")
	}
	if err = domain.Endpoint(in.Kind, in.Key, in.API, in.BaseURL); err != nil {
		return
	}
	if err = domain.KeyAction(in.KeyAction, in.Secret); err != nil {
		return
	}
	key := in.Secret
	in.Secret = ""
	if in.ProviderID != "" {
		if !domain.ValidID(in.ProviderID) {
			return report, domain.Invalid("providerId")
		}
		p, e := s.Store.Get(ctx, in.ProviderID, true)
		if e != nil {
			return report, e
		}
		if p.Revision != rev {
			return report, domain.Stale
		}
		if p.Key != in.Key || p.Kind != in.Kind {
			return report, domain.Invalid("providerKey")
		}
		if test {
			for _, m := range p.Config.Models {
				if m.ID == in.Model {
					target = m.UUID
					break
				}
			}
		} else {
			target = p.ID
		}
		if in.KeyAction == "keep" && p.AuthMode == "apiKey" && !p.HasKey {
			return report, domain.MissingKey
		}
		if in.KeyAction == "keep" && p.HasKey {
			if p.Config.API != in.API || p.Config.BaseURL != in.BaseURL {
				return report, domain.Changed
			}
			if p.KeyID != keyID {
				return report, domain.Unavailable
			}
			key, e = s.Vault.Open(p.Cipher, binding(p))
			if e != nil || key == "" {
				return report, domain.Unavailable
			}
		}
	}
	if key == "" && in.Kind == "catalog" {
		return report, domain.MissingKey
	}
	return s.Call(ctx, in, key)
}
