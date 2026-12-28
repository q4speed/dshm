package repository

import (
	"reflect"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/audit"
	"gorm.io/gorm"
)

func recordChanges(tx *gorm.DB, a domain.Actor, action string, old, p domain.Provider) error {
	record := func(resource, id, verb string, c audit.ModelChanges) error {
		c.Revision = p.Revision
		return audit.Model(tx, a.Request, a.ID, resource, id, verb, "success", "", c)
	}
	modelsChanged := !reflect.DeepEqual(old.Config.Models, p.Config.Models)
	change := audit.ModelChanges{Enabled: &p.Enabled, Count: len(p.Config.Models)}
	for _, item := range []struct {
		name string
		diff bool
	}{
		{"displayName", old.Name != p.Name}, {"enabled", old.Enabled != p.Enabled},
		{"api", old.Config.API != p.Config.API}, {"baseURL", old.Config.BaseURL != p.Config.BaseURL},
		{"retryPolicy", !reflect.DeepEqual(old.Config.Retry, p.Config.Retry)},
		{"models", modelsChanged},
	} {
		if item.diff {
			change.Fields = append(change.Fields, item.name)
		}
	}
	if err := record("model_provider", p.ID, action, change); err != nil {
		return err
	}
	if action != "delete" && !modelsChanged {
		return nil
	}
	prev := make(map[string]domain.Model, len(old.Config.Models))
	for _, m := range old.Config.Models {
		prev[m.UUID] = m
	}
	if action != "delete" {
		for _, m := range p.Config.Models {
			prior, found := prev[m.UUID]
			delete(prev, m.UUID)
			if reflect.DeepEqual(m, prior) {
				continue
			}
			verb := "update"
			if !found {
				verb = "create"
			} else if m.Enabled != prior.Enabled {
				verb = "disable"
				if m.Enabled {
					verb = "enable"
				}
			}
			if err := record("model", m.UUID, verb, audit.ModelChanges{Enabled: &m.Enabled}); err != nil {
				return err
			}
		}
	}
	for id := range prev {
		if err := record("model", id, "delete", audit.ModelChanges{}); err != nil {
			return err
		}
	}
	return nil
}
