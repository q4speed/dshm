package service

import "github.com/q4speed/1panel-dsh/server/backend/src/modules/models/domain"

// DeliveryKey is used only after matching the current authorized configuration.
func (s Service) DeliveryKey(p domain.Provider) (string, error) {
	if !p.Enabled || !p.HasKey || p.KeyID != keyID || p.SecretID == "" {
		return "", domain.Unavailable
	}
	return s.Vault.Open(p.Cipher, binding(p))
}
