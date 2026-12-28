package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
)

// Vault keeps the installation key outside PostgreSQL. The state directory
// must be backed up with the database. Reading a secret never generates a key.
type Vault struct{ Dir, Filename string }

func (v Vault) Key(create bool) ([]byte, error) {
	path := filepath.Join(v.Dir, v.Filename)
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && create {
		if err = os.MkdirAll(v.Dir, 0700); err != nil {
			return nil, err
		}
		tmp, e := os.CreateTemp(v.Dir, ".instance-key-*")
		if e != nil {
			return nil, e
		}
		defer os.Remove(tmp.Name())
		buf := make([]byte, 32)
		defer clear(buf)
		rand.Read(buf)
		_, e = tmp.Write(buf)
		if err = errors.Join(e, tmp.Sync(), tmp.Close()); err != nil {
			return nil, err
		}
		if err = os.Link(tmp.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		key, err = os.ReadFile(path)
	}
	if err != nil || len(key) != 32 {
		return nil, errors.New("instance key unavailable")
	}
	return key, nil
}

func (v Vault) aead(create bool) (cipher.AEAD, error) {
	key, err := v.Key(create)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func (v Vault) Seal(value string, binding []byte) ([]byte, error) {
	return v.seal(value, binding, true)
}

// SealExisting fails closed if an installation with stored ciphertext has lost its key.
func (v Vault) SealExisting(value string, binding []byte) ([]byte, error) {
	return v.seal(value, binding, false)
}
func (v Vault) seal(value string, binding []byte, create bool) ([]byte, error) {
	a, err := v.aead(create)
	if err != nil {
		return nil, err
	}
	return a.Seal(nil, nil, []byte(value), binding), nil
}
func (v Vault) Open(value, binding []byte) (string, error) {
	a, err := v.aead(false)
	if err != nil {
		return "", err
	}
	raw, err := a.Open(nil, nil, value, binding)
	defer clear(raw)
	return string(raw), err
}
