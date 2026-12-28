package audit

import (
	"encoding/json"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Settings receives only retention values or a list of changed field names.
func Settings(tx *gorm.DB, request, actor, resource, action, result string, changes map[string]any) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	data, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	return tx.Exec(`INSERT INTO audit_events(id,request_id,actor_type,actor_id,source,module,resource_type,action,result,changes)
 VALUES(?,?,'account',?,'console','system',?,?,?,?::jsonb)`, id, request, actor, resource, action, result, string(data)).Error
}
