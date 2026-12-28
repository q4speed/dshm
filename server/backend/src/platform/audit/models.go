package audit

import (
	"encoding/json"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ModelChanges intentionally cannot carry raw configuration or model responses.
type ModelChanges struct {
	Revision int64    `json:"revision,omitempty"`
	Enabled  *bool    `json:"enabled,omitempty"`
	Count    int      `json:"modelCount,omitempty"`
	Fields   []string `json:"fields,omitempty"`
}

func Model(tx *gorm.DB, request, actor, resource, target, action, result, reason string, changes ModelChanges) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	data, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	return tx.Exec(`INSERT INTO audit_events(id,request_id,actor_type,actor_id,source,module,resource_type,resource_id,action,result,reason_code,changes)
 VALUES(?,?,'account',?,'console','models',?,NULLIF(?,''),?,?,NULLIF(?,''),?::jsonb)`, id, request, actor, resource, target, action, result, reason, string(data)).Error
}
