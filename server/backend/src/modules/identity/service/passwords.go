package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strings"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
)

// Bound concurrent Argon2 allocations without introducing an account lockout.
var hashing = make(chan struct{}, 2)

func matches(hash, value string) bool {
	hashing <- struct{}{}
	defer func() { <-hashing }()
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || strings.Join(parts[:4], "$") != "$argon2id$v=19$m=65536,t=3,p=4" {
		// Missing users still incur the same password hashing work.
		_ = hashPassword(value)
		return false
	}
	salt, e := base64.RawStdEncoding.DecodeString(parts[4])
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if e != nil || err != nil || len(salt) != 16 || len(want) != 32 {
		return false
	}
	got := argon2.IDKey([]byte(norm.NFC.String(value)), salt, 3, 65536, 4, 32)
	defer clear(got)
	return subtle.ConstantTimeCompare(got, want) == 1
}
func encodePassword(value string) string {
	hashing <- struct{}{}
	defer func() { <-hashing }()
	return hashPassword(value)
}

func token() string {
	var buf [32]byte
	rand.Read(buf[:])
	return base64.RawURLEncoding.EncodeToString(buf[:])
}
func Digest(raw string) []byte {
	if len(raw) != 43 {
		return nil
	}
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
func linkHash(raw string) string { return hex.EncodeToString(Digest(raw)) }

func (s *Service) Login(ctx context.Context, name, secret, aud, request string, remember bool) (out domain.Session, err error) {
	name = strings.ToLower(strings.TrimSpace(name))
	defer func() {
		if err != nil {
			s.Store.ReportFailure(ctx, request, aud, "login")
		}
	}()
	if !domain.ValidLogin(name) || secret == "" {
		return out, domain.Unauthorized
	}
	r, e := s.Store.Record(ctx, name)
	valid := matches(r.PasswordHash, secret)
	if e != nil || !r.Allowed(aud) {
		return out, domain.Unauthorized
	}
	raw := token()
	if valid {
		out, err = s.Store.Login(ctx, r, Digest(raw), aud, request, remember)
	} else if aud == "console" && strings.HasPrefix(secret, "restore-") {
		hash := s.Store.RecoveryHash(ctx, r.ID)
		if hash == "" || !matches(hash, secret) {
			return out, domain.Unauthorized
		}
		out, err = s.Store.Redeem(ctx, r, hash, request, Digest(raw), remember)
	} else {
		return out, domain.Unauthorized
	}
	if err == nil {
		out.Token = raw
	}
	return
}

func (s *Service) Setup(ctx context.Context, a domain.Actor, digest []byte, pw, confirm string) (domain.Session, error) {
	r, err := s.Store.SetupRecord(ctx, digest, a.Audience)
	if err != nil {
		return domain.Session{}, domain.Unauthorized
	}
	raw := token()
	session, err := s.save(ctx, r, domain.PasswordUpdate{Actor: a, RequestID: a.RequestID, SetupDigest: digest, SessionDigest: Digest(raw), Source: "password.setup"}, pw, confirm)
	if err != nil {
		return domain.Session{}, err
	}
	session.Token = raw
	return session, nil
}

func (s *Service) Change(ctx context.Context, a domain.Actor, current, pw, confirm string) error {
	r, err := s.Store.Detail(ctx, a.Record.ID)
	if err != nil || !matches(r.PasswordHash, current) {
		return domain.WrongPassword
	}
	_, err = s.save(ctx, r, domain.PasswordUpdate{Actor: a, RequestID: a.RequestID, Source: "password.change"}, pw, confirm)
	return err
}
func (s *Service) save(ctx context.Context, r domain.Record, p domain.PasswordUpdate, pw, confirm string) (domain.Session, error) {
	p.AccountID = r.ID
	p.OldHash = r.PasswordHash
	if p.Source != "email.verify" {
		v, err := domain.FormalPassword(pw, confirm)
		if err != nil {
			return domain.Session{}, err
		}
		if matches(r.PasswordHash, v) || (r.RecoveryHash != "" && matches(r.RecoveryHash, v)) {
			return domain.Session{}, domain.Reused
		}
		p.Hash = encodePassword(v)
	} else if pw != "" || confirm != "" {
		return domain.Session{}, domain.Invalid
	}
	out, err := s.Store.Complete(ctx, p)
	if err != nil {
		return domain.Session{}, err
	}
	if p.Hash != "" {
		s.Presence.Revoke(r.ID)
	}
	return out, nil
}
