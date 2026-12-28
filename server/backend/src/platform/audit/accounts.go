package audit

import (
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"log/slog"
)

func Warn(request string) { slog.Error("audit write failed", "request_id", request) }
func Account(tx *gorm.DB, request, actor, target, action, source, result string) error {
	switch action {
	case "create", "update", "enable", "disable", "delete", "reset_password.replace", "sessions.revoke", "login", "logout", "initial.redeem", "reset.redeem", "forced.redeem", "password.change", "password.setup", "email.verify", "email.request", "password.recover", "challenge.redeem", "recovery.issue":
	default:
		return errors.New("unregistered account action")
	}
	kind := "account"
	if actor == "" {
		kind = "anonymous"
	}
	if source == "cli" {
		kind = "operator"
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return tx.Exec(`INSERT INTO audit_events(id,request_id,actor_type,actor_id,source,module,resource_type,resource_id,action,result)
 VALUES(?,?,?,NULLIF(?,''),?,'identity','account',NULLIF(?,''),?,?)`, id, request, kind, actor, source, target, action, result).Error
}
