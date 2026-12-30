package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/delivery/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/delivery/transport"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models"
	md "github.com/q4speed/1panel-dsh/server/backend/src/modules/models/domain"
	mr "github.com/q4speed/1panel-dsh/server/backend/src/modules/models/repository"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools"
	td "github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
	"gorm.io/gorm"
	"os"
	"path/filepath"
	"slices"
)

// ManagedModules connects the two existing catalogs to the authenticated client projection.
func ManagedModules(db *gorm.DB, dir string) ([]httpx.Module, error) {
	instance, e := instanceID(dir)
	if e != nil {
		return nil, e
	}
	ext := tools.New(db, dir)
	h := &transport.Handler{Download: ext.Service.Artifact}
	h.Source = func(ctx context.Context, subject string, q domain.Request) (out domain.Batch, err error) {
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var e error
			out, e = project(ctx, tx, dir, instance, subject, q)
			return e
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
		return
	}
	h.Receipt = func(ctx context.Context, request, subject, session, digest, status string) error {
		// Store only a non-reusable correlation ID. Duplicate retries within a session are idempotent.
		correlation := domain.Digest([]byte(session + digest))
		result := "success"
		if status == "blocked" {
			result = "failure"
		}
		return db.WithContext(ctx).Exec(`INSERT INTO audit_events(id,request_id,actor_type,actor_id,source,module,resource_type,resource_id,action,result,changes)
 SELECT ?,?,'account',?,'client','sync','managed_config',?,?,?,'{}'::jsonb
 WHERE NOT EXISTS (SELECT 1 FROM audit_events WHERE module='sync' AND resource_id=? AND action=?)`, uuid.New(), request, subject, correlation, status, result, correlation, status).Error
	}
	modules := []httpx.Module{models.New(db, dir).Routes(), ext.Routes()}
	for _, m := range modules {
		for i, r := range m.Admin {
			m.Admin[i] = h.Wrap(r)
		}
	}
	return append(modules, h.Routes()), nil
}
func instanceID(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	file := filepath.Join(dir, "instance-id")
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		f, e := os.CreateTemp(dir, ".instance-")
		if e != nil {
			return "", e
		}
		defer os.Remove(f.Name())
		_, e = f.WriteString(uuid.NewString())
		closed := f.Close()
		if e != nil {
			return "", e
		}
		if closed != nil {
			return "", closed
		}
		if e = os.Link(f.Name(), file); e != nil && !os.IsExist(e) {
			return "", e
		}
		data, err = os.ReadFile(file)
	}
	if err != nil || uuid.Validate(string(data)) != nil {
		return "", errors.New("invalid instance identifier")
	}
	return string(data), nil
}

// project only decrypts requested slots after rebuilding the entire authorized
// snapshot and matching its digest in the same database transaction.
func project(ctx context.Context, tx *gorm.DB, dir, instance, subject string, q domain.Request) (domain.Batch, error) {
	var out domain.Batch
	c := domain.Snapshot{Instance: instance, Subject: subject, Complete: true, Providers: []domain.Resource{}, Extensions: []domain.Resource{}, Refs: []string{}}
	ms := models.New(tx, dir).Service
	ts := tools.New(tx, dir).Service
	providers, e := (mr.Store{DB: tx}).Enabled(ctx)
	if e != nil {
		return out, e
	}
	getters := map[string]func() (string, error){}
	for _, p := range providers {
		p.Config.Models = slices.DeleteFunc(p.Config.Models, func(m md.Model) bool { return !m.Enabled })
		if len(p.Config.Models) == 0 {
			continue
		}
		config, e := json.Marshal(p.Config)
		if e != nil {
			return out, e
		}
		item := domain.Resource{ID: p.ID, Kind: "provider", Key: p.Key, Revision: p.Revision, Name: p.Name, Config: config}
		if p.AuthMode == "apiKey" && !p.HasKey {
			return out, md.Unavailable
		}
		if p.HasKey {
			ref := "model-" + p.ID
			item.Refs = map[string]string{"apiKey": ref}
			getters[ref] = func() (string, error) {
				current, e := ms.Store.Get(ctx, p.ID, true)
				if e != nil {
					return "", e
				}
				if current.Revision != p.Revision {
					return "", domain.Conflict
				}
				return ms.DeliveryKey(current)
			}
		}
		c.Providers = append(c.Providers, item)
	}
	items, e := ts.Store.List(ctx)
	if e != nil {
		return out, e
	}
	for _, x := range items {
		if !x.Enabled || x.Origin == "preinstalled" {
			continue
		}
		art, e := json.Marshal(x.Artifacts)
		if e != nil {
			return out, e
		}
		r := domain.Resource{ID: x.ID, Kind: x.Kind, Name: x.Name, Key: x.Key, Description: x.Description, Version: x.Version, VersionID: x.VersionID, Revision: x.Revision, Range: x.ClientRange, Config: x.Config, Artifacts: art}
		if x.Kind == "connector" {
			var m td.MCP
			if json.Unmarshal(x.Config, &m) != nil {
				return out, td.Invalid
			}
			slots, e := m.Slots(x.Key)
			if e != nil {
				return out, e
			}
			r.Refs = map[string]string{}
			var values map[string]string
			for alias, slot := range slots {
				if m.Sources[alias] != "admin" {
					continue
				}
				ref := "connector-" + domain.Digest([]byte(x.ID+"/"+slot))
				r.Refs[alias] = ref
				getters[ref] = func() (string, error) {
					if values == nil {
						current, e := ts.Store.Get(ctx, x.ID, true)
						if e != nil {
							return "", e
						}
						if current.VersionID != x.VersionID {
							return "", domain.Conflict
						}
						values, e = ts.DeliveryKeys(current)
						if e != nil {
							return "", e
						}
					}
					return values[slot], nil
				}
			}
		}
		c.Extensions = append(c.Extensions, r)
	}
	for ref := range getters {
		c.Refs = append(c.Refs, ref)
	}
	slices.Sort(c.Refs)
	out.Config, e = json.Marshal(c)
	if e != nil {
		return out, e
	}
	out.Digest = domain.Digest(out.Config)
	if q.Digest == "" {
		return out, nil
	}
	if q.Digest != out.Digest {
		return out, domain.Conflict
	}
	out.Values = map[string]string{}
	for _, ref := range q.Refs {
		get := getters[ref]
		if get == nil || out.Values[ref] != "" {
			return out, domain.Denied
		}
		value, e := get()
		if e != nil {
			return out, e
		}
		if value == "" {
			return out, domain.Denied
		}
		out.Values[ref] = value
	}
	return out, nil
}
