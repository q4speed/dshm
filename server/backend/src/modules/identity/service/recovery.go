package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
)

// This use case has no HTTP issuance endpoint.
func (s *Service) IssueRecovery(ctx context.Context) (domain.Issued, error) {
	var request [16]byte
	rand.Read(request[:])
	raw := "restore-" + rand.Text()
	out, err := s.Store.IssueRecovery(ctx, hex.EncodeToString(request[:]), encodePassword(raw))
	if err != nil {
		return domain.Issued{}, err
	}
	out.Password = raw
	return out, nil
}
