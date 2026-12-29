package repository

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/database"
	"gorm.io/gorm"
)

type Store struct{ DB *gorm.DB }

func owner(id string) database.SecretOwner { return database.SecretOwner{Type: "connector", Key: id} }

const selectItems = `SELECT e.id,e.kind,e.origin,e.native_key,e.enabled,e.current_version,e.revision,
 v.id, floor(extract(epoch FROM v.published_at))::bigint,v.display_name,coalesce(v.description,''),
 coalesce(v.client_version_range,''),coalesce(v.icon,'null'),v.config,v.artifacts,
 coalesce((SELECT jsonb_agg(slot ORDER BY slot) FROM managed_secrets WHERE owner_type='connector' AND owner_key=e.id::text),'[]')
 FROM extensions e JOIN extension_versions v ON (v.extension_id,v.version)=(e.id,e.current_version) `

func read(tx *gorm.DB, filter string, args ...any) ([]domain.Item, error) {
	rows, err := tx.Raw(selectItems+filter, args...).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.Item{}
	for rows.Next() {
		var x domain.Item
		var icon, cfg, art, slots []byte
		if err := rows.Scan(&x.ID, &x.Kind, &x.Origin, &x.Key, &x.Enabled, &x.Version, &x.Revision, &x.VersionID, &x.Published, &x.Name, &x.Description, &x.ClientRange, &icon, &cfg, &art, &slots); err != nil {
			return nil, err
		}
		if json.Unmarshal(icon, &x.Icon) != nil || json.Unmarshal(art, &x.Artifacts) != nil || json.Unmarshal(slots, &x.Configured) != nil {
			return nil, errors.New("invalid extension row")
		}
		x.Config = cfg
		for _, f := range x.Artifacts {
			x.Size += f.Size
			if f.Role == "package" {
				x.Filename = f.Path
			}
		}
		items = append(items, x)
	}
	return items, rows.Err()
}
func (s Store) List(ctx context.Context) ([]domain.Item, error) {
	return read(s.DB.WithContext(ctx), "ORDER BY e.updated_at DESC,e.id DESC")
}
func (s Store) Get(ctx context.Context, id string, secret bool) (x domain.Item, err error) {
	if !domain.ValidID(id) {
		return x, domain.Missing
	}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		items, err := read(tx, "WHERE e.id=? FOR SHARE OF e", id)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return domain.Missing
		}
		x = items[0]
		if secret && x.Kind == "connector" {
			values, err := owner(id).Read(tx)
			if err != nil {
				return err
			}
			x.Secrets = map[string]domain.Secret{}
			for slot, v := range values {
				x.Secrets[slot] = domain.Secret{ID: v.ID, KeyID: v.EncryptionKeyID, Ciphertext: v.Ciphertext}
			}
		}
		return nil
	})
	return
}
func (s Store) HasSecrets(ctx context.Context) (bool, error) {
	var used bool
	err := s.DB.WithContext(ctx).Raw("SELECT EXISTS(SELECT FROM managed_secrets WHERE owner_type='connector')").Row().Scan(&used)
	return used, err
}
func (s Store) Exists(ctx context.Context, kind, key string) (bool, error) {
	var found bool
	err := s.DB.WithContext(ctx).Raw(`SELECT EXISTS(SELECT FROM extensions WHERE kind=? AND
 (CASE WHEN kind='connector' THEN upper(replace(native_key,'-','_') COLLATE "C") ELSE native_key END)=
 (CASE WHEN ?='connector' THEN upper(replace(?,'-','_') COLLATE "C") ELSE ? END))`, kind, kind, key, key).Row().Scan(&found)
	return found, err
}
func saveSecrets(tx *gorm.DB, x domain.Item) error {
	o := owner(x.ID)
	old, err := o.Read(tx)
	if err != nil {
		return err
	}
	for slot, c := range x.Secrets {
		if err = o.Replace(tx, old[slot].ID, database.Secret{ID: c.ID, Slot: slot, EncryptionKeyID: c.KeyID, Ciphertext: c.Ciphertext}); err != nil {
			return err
		}
		delete(old, slot)
	}
	for slot, c := range old {
		if err = o.Replace(tx, c.ID, database.Secret{Slot: slot}); err != nil {
			return err
		}
	}
	return nil
}
func version(tx *gorm.DB, x domain.Item, replace bool) error {
	files, err := json.Marshal(x.Artifacts)
	if err != nil {
		return err
	}
	var icon any
	if x.Icon != nil {
		data, e := json.Marshal(x.Icon)
		if e != nil {
			return e
		}
		icon = string(data)
	}
	if replace {
		return tx.Exec(`UPDATE extension_versions SET display_name=?,description=?,icon=?::jsonb,updated_at=clock_timestamp() WHERE id=? AND extension_id=?`, x.Name, x.Description, icon, x.VersionID, x.ID).Error
	}
	if x.Kind == "connector" {
		if err = tx.Exec("DELETE FROM extension_versions WHERE extension_id=?", x.ID).Error; err != nil {
			return err
		}
		if err = saveSecrets(tx, x); err != nil {
			return err
		}
	}
	return tx.Exec(`INSERT INTO extension_versions(id,extension_id,version,display_name,description,icon,config,artifacts,client_version_range)
 VALUES(?,?,?,?,?,?::jsonb,?::jsonb,?::jsonb,?)`, x.VersionID, x.ID, x.Version, x.Name, x.Description, icon, string(x.Config), string(files), x.ClientRange).Error
}

// A revision check under the directory row lock also covers file inspections and encryption performed before this transaction.
func (s Store) Write(ctx context.Context, a domain.Actor, x domain.Item, action string) error {
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var sameVersion bool
		var ver string
		if x.Revision == 0 {
			if err := tx.Exec(`INSERT INTO extensions(id,kind,origin,native_key,enabled,current_version) VALUES(?,?,?,?,?,?)`, x.ID, x.Kind, x.Origin, x.Key, x.Enabled, x.Version).Error; err != nil {
				return err
			}
		} else {
			var rev int64
			var kind, origin, key string
			if err := tx.Raw(`SELECT revision,kind,origin,native_key,current_version FROM extensions WHERE id=? FOR UPDATE`, x.ID).Row().Scan(&rev, &kind, &origin, &key, &ver); err != nil {
				return domain.Conflict
			}
			if rev != x.Revision || kind != x.Kind || origin != x.Origin || key != x.Key {
				return domain.Conflict
			}
			if x.BuiltIn() && (action == "delete" || kind != "connector") {
				return domain.Protected
			}
			sameVersion = ver == x.Version
			if action == "delete" {
				if err := owner(x.ID).Delete(tx); err != nil {
					return err
				}
				if err := tx.Exec("DELETE FROM extension_versions WHERE extension_id=?", x.ID).Error; err != nil {
					return err
				}
				if err := tx.Exec("DELETE FROM extensions WHERE id=?", x.ID).Error; err != nil {
					return err
				}
			} else if err := tx.Exec(`UPDATE extensions SET enabled=?,current_version=?,revision=revision+1,updated_at=clock_timestamp() WHERE id=?`, x.Enabled, x.Version, x.ID).Error; err != nil {
				return err
			}
		}
		if action != "delete" && action != "enable" && action != "disable" {
			if err := version(tx, x, sameVersion); err != nil {
				return err
			}
		}
		if action == "seed" {
			return nil
		}
		changes := map[string]any{"revision": x.Revision + 1}
		if ver != "" {
			changes["previousVersion"] = ver
		}
		if action != "delete" {
			changes["version"] = x.Version
			changes["enabled"] = x.Enabled
		} else {
			changes["revision"] = x.Revision
		}
		return audit(tx, a, x.ID, x.Kind, action, "success", changes)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return domain.Duplicate
	}
	return err
}
func audit(tx *gorm.DB, a domain.Actor, id, kind, action, result string, changes map[string]any) error {
	data, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	return tx.Exec(`INSERT INTO audit_events(id,request_id,actor_type,actor_id,source,module,resource_type,resource_id,action,result,changes)
 VALUES(?,?,'account',?,'console','extensions',?,NULLIF(?,''),?,?,?::jsonb)`, domain.ID(), a.Request, a.ID, kind, id, action, result, string(data)).Error
}
func (s Store) Probe(ctx context.Context, a domain.Actor, id, result string) error {
	return audit(s.DB.WithContext(ctx), a, id, "connector", "test", result, map[string]any{})
}
