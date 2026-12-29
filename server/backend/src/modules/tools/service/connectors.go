package service

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/domain"
	"reflect"
	"strconv"
	"strings"
	"time"
)

const keyID = "connectors-v1"

func binding(x domain.Item, m domain.MCP, slot, id string) []byte {
	if len(m.Args) == 0 {
		m.Args = nil
	}
	b, _ := json.Marshal([]any{"v1", "connector", keyID, x.ID, x.VersionID, slot, id, m.Transport, m.URL, m.Command, m.Args, m.Cwd})
	return b
}

type resolved struct {
	values              map[string]string // slot -> value, kept within this operation
	sameTarget, changed bool
}

func (s Service) resolve(old domain.Item, m domain.MCP, inputs map[string]string, test bool) (resolved, error) {
	r := resolved{values: map[string]string{}}
	slots, err := m.Slots(old.Key)
	if err != nil {
		return r, err
	}
	var previous domain.MCP
	if old.Revision != 0 && json.Unmarshal(old.Config, &previous) != nil {
		return r, domain.Invalid
	}
	r.sameTarget = m.SameTarget(previous)
	for ref, v := range inputs {
		if slots[ref] == "" || !test && m.Sources[ref] != "admin" || strings.TrimSpace(v) == "" || len(v) > 8192 || strings.ContainsAny(v, "\x00\r\n") {
			return r, domain.Invalid
		}
	}
	for ref, slot := range slots {
		v := inputs[ref]
		if m.Sources[ref] == "user" {
			if test {
				if v == "" {
					return r, domain.Invalid
				}
				r.values[slot] = v
			}
			continue
		}
		c := old.Secrets[slot]
		var saved string
		if r.sameTarget && c.ID != "" {
			if c.KeyID != keyID {
				return r, domain.Credential
			}
			saved, err = s.Vault.Open(c.Ciphertext, binding(old, previous, slot, c.ID))
			if err != nil {
				return r, domain.Credential
			}
		}
		if v == "" {
			v = saved
		}
		if v == "" {
			return r, domain.Failure("credential_required")
		}
		r.changed = r.changed || v != saved
		r.values[slot] = v
	}
	return r, nil
}
func (s Service) seal(ctx context.Context, x *domain.Item, m domain.MCP, r resolved) error {
	old := x.Secrets
	hasKeys := len(old) > 0
	if len(r.values) > 0 && !hasKeys {
		var err error
		hasKeys, err = s.Store.HasSecrets(ctx)
		if err != nil {
			return err
		}
	}
	x.Secrets = map[string]domain.Secret{}
	for slot, v := range r.values {
		id := old[slot].ID
		if !r.sameTarget || id == "" {
			id = domain.ID()
		}
		seal := s.Vault.Seal
		if hasKeys {
			seal = s.Vault.SealExisting
		}
		b, e := seal(v, binding(*x, m, slot, id))
		if e != nil {
			return domain.Credential
		}
		x.Secrets[slot] = domain.Secret{ID: id, KeyID: keyID, Ciphertext: b}
	}
	return nil
}
func (s Service) Save(ctx context.Context, a domain.Actor, id string, rev int64, in domain.Connector) (string, error) {
	name, desc := strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	if name == "" || desc == "" || len([]rune(name)) > 128 || len([]rune(desc)) > 2048 {
		return "", domain.Invalid
	}
	icon, err := iconData(in.Icon)
	if err != nil {
		return "", err
	}
	x := domain.New("connector", "custom", in.Key)
	x.Version = "1"
	action := "create"
	var previous domain.MCP
	if id != "" {
		x, err = s.existing(ctx, id, rev)
		if err != nil {
			return "", err
		}
		if x.Kind != "connector" || x.Key != in.Key || json.Unmarshal(x.Config, &previous) != nil {
			return "", domain.Invalid
		}
		action = "update"
	} else if found, e := s.Store.Exists(ctx, "connector", in.Key); e != nil {
		return "", e
	} else if found {
		return "", domain.Duplicate
	}
	r, err := s.resolve(x, in.Config, in.Inputs, false)
	if err != nil {
		return "", err
	}
	before, _ := json.Marshal(previous)
	cfg, _ := json.Marshal(in.Config)
	changed := !bytes.Equal(before, cfg) || r.changed
	if changed {
		if id != "" {
			v, e := strconv.ParseInt(x.Version, 10, 64)
			if e != nil {
				return "", e
			}
			x.Version = strconv.FormatInt(v+1, 10)
			x.VersionID = domain.ID()
		}
		if err := s.seal(ctx, &x, in.Config, r); err != nil {
			return "", err
		}
		// Keep unknown top-level fields when editing a newer document.
		var existing map[string]json.RawMessage
		if len(x.Config) > 0 && json.Unmarshal(x.Config, &existing) == nil {
			var known map[string]json.RawMessage
			if err := json.Unmarshal(before, &known); err != nil {
				return "", err
			}
			for key := range known {
				delete(existing, key)
			}
			if err := json.Unmarshal(cfg, &existing); err != nil {
				return "", err
			}
			cfg, _ = json.Marshal(existing)
		}
		x.Config = cfg
	}
	var staged []domain.Artifact
	oldIcon := x.Icon
	if len(icon) > 0 {
		if x.Icon != nil && x.Icon.File != nil && x.Icon.File.SHA256 == digest(icon) {
			in.Icon = x.Icon
		} else {
			f, e := s.put(x.ID, "icon", "icon.png", icon)
			if e != nil {
				return "", e
			}
			staged = append(staged, f)
			in.Icon = &domain.Icon{Type: "upload", File: &f}
		}
	}
	if !changed && reflect.DeepEqual(x.Icon, in.Icon) && x.Name == name && x.Description == desc {
		return x.ID, nil
	}
	x.Name, x.Description, x.Icon = name, desc, in.Icon
	if err := s.commit(ctx, a, x, action, staged); err != nil {
		return "", err
	}
	if oldIcon != nil && oldIcon.File != nil && oldIcon != x.Icon {
		s.discard(x.ID, *oldIcon.File)
	}
	return x.ID, nil
}
func (s Service) Test(ctx context.Context, a domain.Actor, id string, rev int64, in domain.Connector) (tools []string, err error) {
	x := domain.Item{Key: in.Key}
	if id != "" {
		x, err = s.existing(ctx, id, rev)
		if err != nil {
			return nil, err
		}
		if x.Kind != "connector" || x.Key != in.Key {
			return nil, domain.Invalid
		}
	}
	defer func() {
		result := "success"
		if err != nil {
			result = "failure"
		}
		auditCtx, done := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer done()
		if e := s.Store.Probe(auditCtx, a, id, result); e != nil {
			tools = nil
			err = e
		}
	}()
	m := in.Config
	if m.Transport != "streamable-http" {
		return nil, domain.Failure("client_test_required")
	}
	r, err := s.resolve(x, m, in.Inputs, true)
	if err != nil {
		return nil, err
	}
	if len(r.values) > 0 && !strings.HasPrefix(m.URL, "https://") {
		return nil, domain.Failure("https_required")
	}
	headers := map[string]string{}
	for k, v := range m.Headers {
		slot := "header:" + strings.ToLower(k)
		if secret, ok := r.values[slot]; ok {
			v = secret
		}
		if strings.EqualFold(k, "Authorization") && m.Auth == "token" {
			v = "Bearer " + r.values["bearer"]
		}
		headers[k] = v
	}
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	tools, err = s.Probe(ctx, m.URL, headers)
	if err == domain.Failure("oauth_challenge") {
		if m.Auth == "oauth" {
			return nil, nil
		}
		return nil, domain.Failure("probe_auth")
	}
	if err != nil {
		return nil, err
	}
	for i, name := range tools {
		for _, v := range r.values {
			if strings.Contains(name, v) {
				tools[i] = "***"
				break
			}
		}
	}
	return tools, nil
}
