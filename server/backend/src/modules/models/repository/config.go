package repository

import (
	"encoding/json"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/domain"
)

type object = map[string]json.RawMessage

// Preserve future fields already stored by a newer server without accepting
// arbitrary fields from an API request. Match model objects by UUID, never index.
func encodeConfig(old domain.Provider, next domain.Config, auth string) ([]byte, error) {
	data, e := json.Marshal(struct {
		domain.Config
		Auth string `json:"authMode"`
	}{next, auth})
	if e != nil || len(old.Stored) == 0 {
		return data, e
	}
	var before, after object
	if e = json.Unmarshal(old.Stored, &before); e != nil {
		return nil, e
	}
	if e = json.Unmarshal(data, &after); e != nil {
		return nil, e
	}
	var models, updated []object
	if e = json.Unmarshal(before["models"], &models); e != nil {
		return nil, e
	}
	if e = json.Unmarshal(after["models"], &updated); e != nil {
		return nil, e
	}
	byID := make(map[string]object, len(models))
	for _, m := range models {
		byID[string(m["uuid"])] = m
	}
	for _, m := range updated {
		prev := byID[string(m["uuid"])]
		for _, k := range []string{"name", "input", "contextWindow", "maxTokens", "reasoningEfforts", "description", "systemPromptUpdate", "toolUpdate"} {
			delete(prev, k)
		}
		for k, v := range prev {
			if _, ok := m[k]; !ok {
				m[k] = v
			}
		}
	}
	after["models"], e = json.Marshal(updated)
	if e != nil {
		return nil, e
	}
	delete(before, "retryPolicy")
	for k, v := range after {
		before[k] = v
	}
	return json.Marshal(before)
}
