package mailer

import "github.com/q4speed/1panel-dsh/server/backend/src/platform/secrets"

// Preserve the original installation filenames and ciphertext format.
type Vault struct{ Dir string }

func (v Vault) CodeKey(create bool) ([]byte, error) {
	return (secrets.Vault{Dir: v.Dir, Filename: "mail-code.key"}).Key(create)
}
func (v Vault) smtp() secrets.Vault { return secrets.Vault{Dir: v.Dir, Filename: "smtp.key"} }
func (v Vault) Seal(value string, binding []byte) ([]byte, error) {
	return v.smtp().Seal(value, binding)
}
func (v Vault) SealExisting(value string, binding []byte) ([]byte, error) {
	return v.smtp().SealExisting(value, binding)
}
func (v Vault) Open(value, binding []byte) (string, error) { return v.smtp().Open(value, binding) }
