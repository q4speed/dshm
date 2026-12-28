package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
)

// The installation key stays outside PostgreSQL. Bind each short code to a
// fresh issuance so a database snapshot alone cannot be used to try all codes.
func codeHash(key []byte, c domain.Challenge, code string) string {
	mac := hmac.New(sha256.New, key)
	// Profile codes cannot be redeemed through the legacy confirm endpoint.
	if c.ForProfile {
		mac.Write([]byte("profile/"))
	}
	fmt.Fprintf(mac, "%s/%s/%s/%s", c.ID, c.AccountID, c.Purpose, code)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) send(ctx context.Context, a domain.Actor, r domain.Record, purpose, email string) error {
	return s.issue(ctx, a, r, domain.Challenge{EmailSnapshot: email, Purpose: purpose})
}

func (s *Service) issue(ctx context.Context, a domain.Actor, r domain.Record, c domain.Challenge) error {
	// Reject addresses owned by anyone else before generating a code or
	// opening a relay. IssueCode rechecks under lock before writing the proof.
	if c.Purpose == "verify_link" {
		taken, err := s.Store.EmailTaken(ctx, r.ID, c.EmailSnapshot)
		if err != nil {
			return err
		}
		if taken {
			return domain.EmailUsed
		}
	}
	if s.Mail == nil || s.CodeKey == nil {
		return domain.Delivery
	}
	sender, err := s.Mail(ctx)
	if err != nil || sender == nil {
		return domain.Delivery
	}
	key, err := s.CodeKey(true)
	if err != nil {
		return domain.Delivery
	}
	defer clear(key)
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return domain.Delivery
	}
	code := fmt.Sprintf("%06d", n.Int64())
	c.ID, c.AccountID = uuid.NewString(), r.ID
	c.SecretHash = codeHash(key, c, code)
	if err = s.Store.IssueCode(ctx, a, r, c); err != nil {
		return err
	}
	err = sender.Send(ctx, c.EmailSnapshot, strings.TrimSuffix(c.Purpose, "_link")+"_code", code)
	if err != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = s.Store.CancelCode(cleanup, c.ID)
		s.Store.ReportFailure(cleanup, a.RequestID, a.Audience, "email.request")
		return domain.Delivery
	}
	return nil
}

func (s *Service) RequestCode(ctx context.Context, email, request string) (domain.CodeDelivery, error) {
	r, err := s.Store.ByEmail(ctx, email)
	if err == domain.NotFound {
		pending, lookupErr := s.Store.HasPendingEmail(ctx, email)
		if lookupErr != nil {
			return "", lookupErr
		}
		if pending {
			return domain.CodeUnverified, nil
		}
		return domain.CodeUnavailable, nil
	}
	if err != nil {
		return "", err
	}
	if !r.Enabled {
		return domain.CodeUnavailable, nil
	}
	err = s.send(ctx, domain.Actor{Audience: "public", RequestID: request}, r, "reset_link", r.Email)
	switch err {
	case nil:
		return domain.CodeSent, nil
	case domain.CodeLimited:
		return domain.CodeThrottled, nil
	case domain.CodeLocked:
		return domain.CodeBlocked, nil
	case domain.Delivery:
		return domain.CodeFailed, nil
	case domain.Stale, domain.Forbidden, domain.NotFound:
		return domain.CodeUnavailable, nil
	default:
		return "", err
	}
}

func (s *Service) ConfirmPassword(ctx context.Context, email, code, pw, confirm, request string) error {
	r, err := s.Store.ByEmail(ctx, email)
	if err != nil || !r.Enabled {
		return domain.InvalidCode
	}
	return s.completeCode(ctx, r, domain.Actor{RequestID: request}, "reset", email, code, pw, confirm)
}

func (s *Service) ConfirmAddress(ctx context.Context, a domain.Actor, email, code string) error {
	r, err := s.Store.Detail(ctx, a.Record.ID)
	if err != nil || !r.Enabled || r.PasswordKind != "regular" || !strings.EqualFold(r.PendingEmail, email) {
		return domain.InvalidCode
	}
	return s.completeCode(ctx, r, a, "verify", email, code, "", "")
}

func (s *Service) checkCode(ctx context.Context, id, purpose, email, code string, profile bool) (domain.Challenge, error) {
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" || s.CodeKey == nil {
		return domain.Challenge{}, domain.InvalidCode
	}
	key, err := s.CodeKey(false)
	if err != nil {
		return domain.Challenge{}, domain.InvalidCode
	}
	defer clear(key)
	return s.Store.CheckCode(ctx, id, purpose, email, func(c domain.Challenge) bool {
		c.ForProfile = profile
		return hmac.Equal([]byte(c.SecretHash), []byte(codeHash(key, c, code)))
	})
}

func (s *Service) completeCode(ctx context.Context, r domain.Record, a domain.Actor, purpose, email, code, pw, confirm string) error {
	proof, err := s.checkCode(ctx, r.ID, purpose+"_link", email, code, false)
	if err != nil {
		return err
	}
	source := "email.verify"
	if purpose == "reset" {
		source = "password.recover"
	}
	_, err = s.save(ctx, r, domain.PasswordUpdate{Actor: a, Source: source, Link: proof.SecretHash, CodeID: proof.ID, RequestID: a.RequestID}, pw, confirm)
	if err == domain.LinkExpired || err == domain.Unauthorized && a.Audience == "" {
		return domain.InvalidCode
	}
	return err
}
