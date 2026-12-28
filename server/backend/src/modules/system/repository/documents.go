package repository

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system/domain"
	"gorm.io/gorm"
)

const (
	loginKey = "login"
	mailKey  = "mail"
)

// A missing group has logical revision 1. Invalid stored data must not silently
// fall back to defaults, particularly for login retention.
func readDocument(tx *gorm.DB, key string, dest any) (int64, bool, error) {
	var raw []byte
	var revision int64
	err := tx.Raw(`SELECT setting_value,revision FROM system_settings WHERE setting_key=?`, key).Row().Scan(&raw, &revision)
	if errors.Is(err, sql.ErrNoRows) {
		return 1, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if err = json.Unmarshal(raw, dest); err != nil {
		return 0, false, errors.New("invalid stored system setting")
	}
	return revision, true, nil
}

// Merge only fields this version owns. Explicit null clears an optional field.
// The revision comparison and the change must happen in the same statement.
func saveDocument(tx *gorm.DB, key string, expected int64, patch any) error {
	raw, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	result := tx.Exec(`UPDATE system_settings
    SET setting_value=setting_value || ?::jsonb, revision=revision+1, updated_at=clock_timestamp()
    WHERE setting_key=? AND revision=?`, string(raw), key, expected)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 && expected == 1 {
		result = tx.Exec(`INSERT INTO system_settings(setting_key,setting_value,revision)
   VALUES(?,?::jsonb,2) ON CONFLICT(setting_key) DO NOTHING`, key, string(raw))
		if result.Error != nil {
			return result.Error
		}
	}
	if result.RowsAffected != 1 {
		return domain.Stale
	}
	return nil
}

// Only the encrypted bytes are serializable. API password fields never belong
// to the persisted document. Encoding/json uses Base64 for []byte.
type mailDocument struct {
	Host              string `json:"host"`
	Port              int    `json:"port"`
	Encryption        string `json:"encryption"`
	Sender            string `json:"sender"`
	Username          string `json:"username"`
	EncryptedPassword []byte `json:"encryptedPassword"`
}

func mailFields(m domain.StoredMail) mailDocument {
	return mailDocument{Host: m.Host, Port: m.Port, Encryption: m.Encryption, Sender: m.Sender, Username: m.Username, EncryptedPassword: m.EncryptedPassword}
}
func (d mailDocument) stored(rev int64) (domain.StoredMail, error) {
	m := domain.Mail{Host: d.Host, Port: d.Port, Encryption: d.Encryption, Sender: d.Sender, Username: d.Username}
	if err := m.Validate(); err != nil || (m.Username == "") != (len(d.EncryptedPassword) == 0) {
		return domain.StoredMail{}, errors.New("invalid stored mail settings")
	}
	return domain.StoredMail{Mail: m, Revision: rev, EncryptedPassword: d.EncryptedPassword}, nil
}
