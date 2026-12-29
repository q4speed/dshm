package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/audit"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/database"
	"gorm.io/gorm"
)

type Store struct{ DB *gorm.DB }

const columns = `id,provider_key,kind,coalesce(display_name,''),enabled,config,
 EXISTS(SELECT FROM managed_secrets WHERE owner_type='model_provider' AND owner_key=model_providers.id::text AND slot='api_key'),
 config->>'authMode',revision,created_at,updated_at`

type scanner interface{ Scan(...any) error }

func read(row scanner) (p domain.Provider, err error) {
	var data []byte
	fields := []any{&p.ID, &p.Key, &p.Kind, &p.Name, &p.Enabled, &data, &p.HasKey, &p.AuthMode, &p.Revision, &p.Created, &p.Updated}
	if err = row.Scan(fields...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = domain.NotFound
		}
		return
	}
	p.Stored = data
	err = json.Unmarshal(data, &p.Config)
	return
}
func owner(id string) database.SecretOwner {
	return database.SecretOwner{Type: "model_provider", Key: id}
}
func lookup(db *gorm.DB, id string, secret, lock bool) (domain.Provider, error) {
	clause := ""
	if lock {
		clause = " FOR UPDATE"
	}
	p, err := read(db.Raw("SELECT "+columns+" FROM model_providers WHERE id=?"+clause, id).Row())
	if err != nil || !secret {
		return p, err
	}
	values, err := owner(p.ID).Read(db)
	if err != nil {
		return p, err
	}
	v := values["api_key"]
	p.SecretID, p.Cipher, p.KeyID = v.ID, v.Ciphertext, v.EncryptionKeyID
	p.HasKey = v.ID != ""
	return p, nil
}
func (s Store) Get(ctx context.Context, id string, secret bool) (p domain.Provider, err error) {
	db := s.DB.WithContext(ctx)
	if !secret {
		return lookup(db, id, false, false)
	}
	err = db.Transaction(func(tx *gorm.DB) error { var e error; p, e = lookup(tx, id, true, false); return e }, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return
}

func (s Store) List(ctx context.Context, f domain.Filter) (out domain.List, err error) {
	out.Items = []domain.Provider{}
	out.Page = f.Page
	out.Size = f.Size
	db := s.DB.WithContext(ctx)
	err = db.Transaction(func(tx *gorm.DB) error {
		var keys []struct {
			ProviderKey string
			Enabled     bool
		}
		if e := tx.Raw("SELECT provider_key, enabled FROM model_providers ORDER BY provider_key").Scan(&keys).Error; e != nil {
			return e
		}
		out.Keys = make([]string, 0, len(keys))
		for _, x := range keys {
			out.Keys = append(out.Keys, x.ProviderKey)
			if x.Enabled {
				out.Enabled++
			}
		}
		out.Count = len(keys)
		out.Total = out.Count
		where := " FROM model_providers WHERE true"
		var args []any
		if f.Status != "" {
			where += " AND enabled=?"
			args = append(args, f.Status == "enabled")
			out.Total = out.Enabled
			if f.Status == "disabled" {
				out.Total = out.Count - out.Enabled
			}
		}
		if f.Keyword != "" {
			where += ` AND (strpos(lower(concat_ws(' ',display_name,provider_key,config->>'baseURL')),lower(?))>0
 OR EXISTS (SELECT FROM jsonb_array_elements(config->'models') AS m
 WHERE strpos(lower(concat_ws(' ',m->>'id',m->>'name')),lower(?))>0))`
			args = append(args, f.Keyword, f.Keyword)
			if e := tx.Raw("SELECT count(*)"+where, args...).Row().Scan(&out.Total); e != nil {
				return e
			}
		}
		offset := int64(f.Page-1) * int64(f.Size)
		if offset >= int64(out.Total) {
			return nil
		}
		order := " ORDER BY updated_at DESC,id DESC"
		if f.Sort == "asc" {
			order = " ORDER BY updated_at,id"
		}
		rows, e := tx.Raw("SELECT "+columns+where+order+" LIMIT ? OFFSET ?", append(args, f.Size, offset)...).Rows()
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			p, e := read(rows)
			if e != nil {
				return e
			}
			out.Items = append(out.Items, p)
		}
		return rows.Err()
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return
}

func (s Store) Write(ctx context.Context, a domain.Actor, action, id string, rev int64, mutate func(domain.Provider) (domain.Provider, error)) (p domain.Provider, err error) {
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var old domain.Provider
		var e error
		if id != "" {
			old, e = lookup(tx, id, true, true)
			if e != nil {
				return e
			}
			if old.Revision != rev {
				return domain.Stale
			}
		}
		if action == "delete" {
			if e = owner(old.ID).Delete(tx); e != nil {
				return e
			}
			if e = tx.Exec("DELETE FROM model_providers WHERE id=? AND revision=?", id, rev).Error; e != nil {
				return e
			}
			return recordChanges(tx, a, action, old, old)
		}
		// Never silently regenerate the installation key after restoring a database.
		if action == "create" || action == "update" {
			if e = tx.Raw("SELECT EXISTS (SELECT FROM managed_secrets WHERE owner_type='model_provider')").Row().Scan(&old.KeyInUse); e != nil {
				return e
			}
		}
		p, e = mutate(old)
		if e != nil {
			return e
		}
		if reflect.DeepEqual(p, old) {
			return nil
		}
		keyChanged := !reflect.DeepEqual(old.Cipher, p.Cipher)
		data, e := encodeConfig(old, p.Config, p.AuthMode)
		if e != nil {
			return e
		}
		if id == "" {
			res := tx.Exec(`INSERT INTO model_providers(id,provider_key,kind,display_name,enabled,config)
 VALUES(?,?,?,NULLIF(?,''),?,?::jsonb) ON CONFLICT (provider_key) DO NOTHING`, p.ID, p.Key, p.Kind, p.Name, p.Enabled, string(data))
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return domain.Taken
			}
		} else {
			res := tx.Exec(`UPDATE model_providers SET display_name=NULLIF(?,''),enabled=?,config=?::jsonb,
 revision=revision+1,updated_at=clock_timestamp() WHERE id=? AND revision=?`, p.Name, p.Enabled, string(data), id, rev)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return domain.Stale
			}
		}
		if keyChanged {
			if e = owner(p.ID).Replace(tx, old.SecretID, database.Secret{ID: p.SecretID, Slot: "api_key", Ciphertext: p.Cipher, EncryptionKeyID: p.KeyID}); e != nil {
				return e
			}
		}
		p, e = lookup(tx, p.ID, false, false)
		if e != nil {
			return e
		}
		if keyChanged && id != "" {
			verb := "key.rotate"
			if !p.HasKey {
				verb = "key.clear"
			}
			if e = audit.Model(tx, a.Request, a.ID, "model_provider", p.ID, verb, "success", "", audit.ModelChanges{Revision: p.Revision}); e != nil {
				return e
			}
		}
		return recordChanges(tx, a, action, old, p)
	})
	if err != nil {
		c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if e := s.Record(c, a, "model_provider", id, action, err); e != nil {
			return p, e
		}
	}
	return p, err
}

func (s Store) Record(ctx context.Context, a domain.Actor, resource, id, action string, cause error) error {
	result, reason := "success", ""
	if cause != nil {
		result, reason = "failure", "internal_error"
		var p domain.Problem
		if errors.As(cause, &p) {
			reason = p.Code
			if action != "models.discover" && action != "test" {
				result = "denied"
			}
		}
	}
	return audit.Model(s.DB.WithContext(ctx), a.Request, a.ID, resource, id, action, result, reason, audit.ModelChanges{})
}
