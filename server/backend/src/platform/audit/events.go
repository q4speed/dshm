// Package audit accepts typed events. Callers never pass arbitrary payloads,
// credentials, raw errors or request bodies into the persistent log.
package audit

import (
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Outcome uint8

const (
	Created Outcome = iota + 1
	AlreadyInitialized
	Failed
)

// InitialAdmin is the first registered action. Call it in the write transaction
// on success, or after rollback for failures and rejected attempts.
func InitialAdmin(tx *gorm.DB, requestID string, target uuid.UUID, outcome Outcome) error {
	var reason, resource any
	var result string
	switch outcome {
	case Created:
		if target == uuid.Nil {
			return errors.New("missing audit target")
		}
		result, resource = "success", target.String()
	case AlreadyInitialized:
		result, reason = "denied", "already_initialized"
	case Failed:
		result, reason = "failure", "installation_failed"
	default:
		return errors.New("unsupported audit outcome")
	}

	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return tx.Exec(`INSERT INTO audit_events
        (id,request_id,actor_type,source,module,resource_type,resource_id,action,result,reason_code)
        VALUES (?,?,'installer','cli','identity','account',?,'initialize',?,?)`,
		id, requestID, resource, result, reason).Error
}
