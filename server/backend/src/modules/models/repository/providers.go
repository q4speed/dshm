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
	"gorm.io/gorm"
)

type Store struct{ DB *gorm.DB }

const columns = `id,provider_key,kind,coalesce(display_name,''),enabled,config,
 api_key_ciphertext IS NOT NULL,revision,created_at,updated_at`

type scanner interface{ Scan(...any) error }

func read(row scanner, secret bool) (p domain.Provider, err error) {
	var data []byte
	fields := []any{&p.ID, &p.Key, &p.Kind, &p.Name, &p.Enabled, &data, &p.HasKey, &p.Revision, &p.Created, &p.Updated}
	if secret {
		fields = append(fields, &p.Cipher, &p.KeyID)
	}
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
func lookup(db *gorm.DB, id string, secret, lock bool) (domain.Provider, error) {
	fields := columns
	clause := ""
	if secret {
		fields += ",api_key_ciphertext,coalesce(encryption_key_id,'')"
	}
	if lock {
		clause = " FOR UPDATE"
	}
	return read(db.Raw("SELECT "+fields+" FROM model_providers WHERE id=?"+clause, id).Row(), secret)
}
func (s Store) Get(ctx context.Context, id string, secret bool) (domain.Provider, error) {
	return lookup(s.DB.WithContext(ctx), id, secret, false)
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
			p, e := read(rows, false)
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
			if e = tx.Exec("DELETE FROM model_providers WHERE id=? AND revision=?", id, rev).Error; e != nil {
				return e
			}
			return recordChanges(tx, a, action, old, old)
		}
		// Never silently regenerate the installation key after restoring a database.
		if action == "create" || action == "update" {
			if e = tx.Raw("SELECT EXISTS (SELECT FROM model_providers WHERE api_key_ciphertext IS NOT NULL)").Row().Scan(&old.KeyInUse); e != nil {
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
		data, e := encodeConfig(old, p.Config)
		if e != nil {
			return e
		}
		if id == "" {
			p, e = read(tx.Raw(`INSERT INTO model_providers(id,provider_key,kind,display_name,enabled,config,api_key_ciphertext,encryption_key_id)
 VALUES(?,?,?,NULLIF(?,''),?,?::jsonb,?,NULLIF(?,'')) ON CONFLICT (provider_key) DO NOTHING RETURNING `+columns,
				p.ID, p.Key, p.Kind, p.Name, p.Enabled, string(data), p.Cipher, p.KeyID).Row(), false)
			if errors.Is(e, domain.NotFound) {
				return domain.Taken
			}
		} else {
			// Keep ciphertext out of RETURNING. Capture the change before replacing the local record.
			p, e = read(tx.Raw(`UPDATE model_providers SET display_name=NULLIF(?,''),enabled=?,config=?::jsonb,
 api_key_ciphertext=?,encryption_key_id=NULLIF(?,''),revision=revision+1,updated_at=clock_timestamp()
 WHERE id=? AND revision=? RETURNING `+columns, p.Name, p.Enabled, string(data), p.Cipher, p.KeyID, id, rev).Row(), false)
		}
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
