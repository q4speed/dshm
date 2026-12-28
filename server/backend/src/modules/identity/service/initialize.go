// Package service implements account use cases independent of the caller and store.
package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
)

type InitialAdminStore interface {
	CreateInitialAdmin(ctx context.Context, requestID string, id uuid.UUID, passwordHash string) error
}

type Installer struct {
	Store InitialAdminStore
}

func (i Installer) Initialize(ctx context.Context, password, confirm string) error {
	normalized, err := domain.FormalPassword(password, confirm)
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return domain.ErrInstall
	}
	requestID := make([]byte, 16)
	rand.Read(requestID)
	// The expensive work must finish before acquiring the database lock.
	hash := encodePassword(normalized)
	return i.Store.CreateInitialAdmin(ctx, hex.EncodeToString(requestID), id, hash)
}

// RFC 9106, second recommended Argon2id profile. Include all parameters in the
// stored value so a future upgrade can still verify existing passwords.
func hashPassword(value string) string {
	const memory, passes, lanes = 64 * 1024, 3, 4
	salt := make([]byte, 16)
	rand.Read(salt)
	plain := []byte(value)
	defer clear(plain)
	key := argon2.IDKey(plain, salt, passes, memory, lanes, 32)
	defer clear(key)
	encode := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, passes, lanes, encode(salt), encode(key))
}
