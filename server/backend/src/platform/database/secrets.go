package database

import (
	"errors"
	"gorm.io/gorm"
)

// SecretOwner identifies the business row locked by the caller. Never accept an owner from a request.
type SecretOwner struct{ Type, Key string }
type Secret struct {
	ID, Slot, EncryptionKeyID string
	Ciphertext                []byte
}

func (o SecretOwner) Read(tx *gorm.DB) (map[string]Secret, error) {
	var rows []Secret
	err := tx.Raw("SELECT id,slot,encryption_key_id,ciphertext FROM managed_secrets WHERE owner_type=? AND owner_key=?", o.Type, o.Key).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make(map[string]Secret, len(rows))
	for _, r := range rows {
		result[r.Slot] = r
	}
	return result, nil
}
func (o SecretOwner) Delete(tx *gorm.DB) error {
	return tx.Exec("DELETE FROM managed_secrets WHERE owner_type=? AND owner_key=?", o.Type, o.Key).Error
}

// Replace updates one slot in the owner's transaction. Rebinding creates a fresh identity.
func (o SecretOwner) Replace(tx *gorm.DB, previous string, next Secret) error {
	var result *gorm.DB
	if previous != "" && previous != next.ID {
		result = tx.Exec("DELETE FROM managed_secrets WHERE id=? AND owner_type=? AND owner_key=? AND slot=?", previous, o.Type, o.Key, next.Slot)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("credential ownership changed")
		}
	}
	if next.ID == "" {
		return nil
	}
	if previous == next.ID {
		result = tx.Exec(`UPDATE managed_secrets SET ciphertext=?,encryption_key_id=?,updated_at=clock_timestamp()
 WHERE id=? AND owner_type=? AND owner_key=? AND slot=?`, next.Ciphertext, next.EncryptionKeyID, next.ID, o.Type, o.Key, next.Slot)
	} else {
		result = tx.Exec(`INSERT INTO managed_secrets(id,owner_type,owner_key,slot,ciphertext,encryption_key_id)
 VALUES (?,?,?,?,?,?)`, next.ID, o.Type, o.Key, next.Slot, next.Ciphertext, next.EncryptionKeyID)
	}
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("credential write conflict")
	}
	return nil
}
