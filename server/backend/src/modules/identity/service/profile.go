package service

import (
	"context"
	"strings"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
)

// This check is advisory. The write path always checks again under the ownership lock.
func (s *Service) EmailAvailable(ctx context.Context, a domain.Actor, scope, email string) (bool, error) {
	email = strings.TrimSpace(email)
	if !domain.ValidEmail(email) {
		return false, domain.InvalidEmail
	}
	var owner string
	switch scope {
	case "profile":
		owner = a.Record.ID
	case "create":
		if a.Audience != "console" {
			return false, domain.Forbidden
		}
	default:
		return false, domain.Invalid
	}
	taken, err := s.Store.EmailTaken(ctx, owner, email)
	return !taken, err
}

func (s *Service) RequestProfileCode(ctx context.Context, a domain.Actor, email string) error {
	email = strings.TrimSpace(email)
	if !domain.ValidEmail(email) {
		return domain.InvalidEmail
	}
	if strings.EqualFold(email, a.Record.Email) {
		return domain.EmailUsed
	}
	return s.issue(ctx, a, a.Record, domain.Challenge{
		Purpose: "verify_link", EmailSnapshot: email, ForProfile: true,
	})
}

func (s *Service) UpdateProfile(ctx context.Context, a domain.Actor, revision int64, in domain.ProfilePatch) (domain.Profile, error) {
	var empty domain.Profile
	r := a.Record
	if r.Revision != revision {
		return empty, domain.Stale
	}
	change := domain.ProfileChange{Revision: revision, DisplayName: r.DisplayName}
	if in.DisplayName != nil {
		name, err := domain.DisplayName(*in.DisplayName)
		if err != nil {
			return empty, err
		}
		change.DisplayName = name
	}
	email := strings.TrimSpace(in.Email)
	if email == "" || strings.EqualFold(r.Email, email) {
		if in.DisplayName == nil || in.Code != "" || in.CurrentPassword != "" {
			return empty, domain.Invalid
		}
		return s.Store.UpdateProfile(ctx, a, change)
	}
	if !domain.ValidEmail(email) {
		return empty, domain.InvalidEmail
	}
	// Only confirming the address assigned at account creation is exempt
	// from re-authentication. Sending a code never grants that exemption.
	if r.Email != "" || !strings.EqualFold(email, r.PendingEmail) {
		if in.CurrentPassword == "" {
			return empty, domain.WrongPassword
		}
		full, err := s.Store.Detail(ctx, r.ID)
		if err != nil {
			return empty, err
		}
		if full.Revision != revision {
			return empty, domain.Stale
		}
		if !matches(full.PasswordHash, in.CurrentPassword) {
			return empty, domain.WrongPassword
		}
	}
	proof, err := s.checkCode(ctx, r.ID, "verify_link", email, in.Code, true)
	if err != nil {
		return empty, err
	}
	change.Verification = &proof
	return s.Store.UpdateProfile(ctx, a, change)
}
