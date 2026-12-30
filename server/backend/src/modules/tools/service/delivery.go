package service

import (
	"context"
	"encoding/json"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/domain"
)

func (s Service) DeliveryKeys(x domain.Item) (map[string]string, error) {
	var m domain.MCP
	if !x.Enabled || x.Kind != "connector" || json.Unmarshal(x.Config, &m) != nil {
		return nil, domain.Invalid
	}
	r, e := s.resolve(x, m, nil, false)
	return r.values, e
}

func (s Service) Artifact(ctx context.Context, id, version, file string) ([]byte, error) {
	x, e := s.Store.Get(ctx, id, false)
	if e != nil || !x.Enabled || x.VersionID != version || x.Origin == "preinstalled" {
		return nil, domain.Missing
	}
	for _, a := range x.Artifacts {
		if a.FileKey == file {
			return s.read(id, a)
		}
	}
	return nil, domain.Missing
}
