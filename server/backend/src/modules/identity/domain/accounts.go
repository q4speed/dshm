package domain

import (
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	WrongPassword = errors.New("wrong_password")
	InvalidEmail  = errors.New("invalid_email")
	Unauthorized  = errors.New("unauthorized")
	Forbidden     = errors.New("forbidden")
	NotFound      = errors.New("not_found")
	Conflict      = errors.New("login_name_taken")
	Invalid       = errors.New("validation_failed")
	Stale         = errors.New("revision_conflict")
	LastAdmin     = errors.New("last_admin")
	Inactive      = errors.New("disabled_account")
	Delivery      = errors.New("mail_unavailable")
	LinkExpired   = errors.New("invalid_link")
	InvalidCode   = errors.New("invalid_email_code")
	CodeLimited   = errors.New("email_code_limited")
	CodeLocked    = errors.New("email_code_locked")
	EmailUsed     = errors.New("email_taken")
	Reused        = errors.New("password_reused")
)

// CodeDelivery carries no account identifiers or mail server diagnostics.
type CodeDelivery string

const (
	CodeSent        CodeDelivery = "sent"
	CodeUnverified  CodeDelivery = "unverified"
	CodeUnavailable CodeDelivery = "unavailable"
	CodeThrottled   CodeDelivery = "limited"
	CodeBlocked     CodeDelivery = "locked"
	CodeFailed      CodeDelivery = "failed"
)

type Account struct {
	ID                 string     `json:"id"`
	LoginName          string     `json:"loginName"`
	DisplayName        string     `json:"displayName"`
	Role               string     `json:"role"`
	ClientAccess       bool       `json:"clientAccess"`
	Enabled            bool       `json:"enabled"`
	MustChangePassword bool       `json:"mustChangePassword"`
	PasswordKind       string     `json:"passwordKind"`
	CreatedAt          time.Time  `json:"createdAt"`
	LastLoginAt        *time.Time `json:"lastLoginAt"`
	Revision           int64      `json:"revision"`
	Online             bool       `json:"online" gorm:"-"`
	EmailHint          string     `json:"emailHint" gorm:"-"`
	PendingHint        string     `json:"pendingHint" gorm:"-"`
}
type Record struct {
	RecoveryHash string `json:"-" gorm:"-"`
	Account
	Email, PendingEmail, PasswordHash string     `json:"-"`
	TemporaryExpiresAt                *time.Time `json:"-"`
	TemporaryRemainingUses            int        `json:"-"`
}

func (r Record) Allowed(audience string) bool {
	return r.Enabled && (audience == "console" && r.Role == "admin" || audience == "client" && r.ClientAccess)
}
func (r Record) EffectiveAdmin() bool { return r.Allowed("console") && r.PasswordKind == "regular" }
func hint(s string) string {
	left, right, ok := strings.Cut(s, "@")
	if !ok || left == "" {
		return ""
	}
	return string([]rune(left)[0]) + "***@" + right
}
func (r Record) Public() Account {
	a := r.Account
	a.EmailHint = hint(r.Email)
	a.PendingHint = hint(r.PendingEmail)
	a.CreatedAt = a.CreatedAt.UTC()
	if a.LastLoginAt != nil {
		d := a.LastLoginAt.UTC()
		a.LastLoginAt = &d
	}
	return a
}
func ValidEmail(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && len(s) <= 254 && strings.Count(s, "@") == 1 && strings.IndexFunc(s, unicode.IsSpace) < 0
}
func ValidLogin(name string) bool { return loginPattern.MatchString(name) }

type Actor struct {
	Record              Record
	Audience, RequestID string
	Digest              []byte
	Expires             *time.Time
}
type Query struct {
	Keyword, Role, Enabled, Online, SortBy, SortOrder string
	Page, PageSize                                    int
}

func (q Query) Valid() bool {
	return utf8.ValidString(q.Keyword) && !strings.ContainsRune(q.Keyword, 0) && utf8.RuneCountInString(q.Keyword) <= 254 && q.Page > 0 && q.Page <= 2147483647 && q.PageSize > 0 && q.PageSize <= 100 &&
		(q.Role == "" || q.Role == "admin" || q.Role == "user") &&
		(q.Enabled == "" || q.Enabled == "true" || q.Enabled == "false") && (q.Online == "" || q.Online == "true" || q.Online == "false") &&
		(q.SortBy == "createdAt" || q.SortBy == "lastLoginAt") && (q.SortOrder == "asc" || q.SortOrder == "desc")
}

type Stats struct {
	SoleAdminID *string `json:"soleAdminId"`
	Total       int64   `json:"total"`
	Enabled     int64   `json:"enabled"`
	Disabled    int64   `json:"disabled"`
	Online      int64   `json:"online"`
}

// ManagedAccount is only returned by the admin account list and detail
// endpoints. Session responses continue to use Account with masked hints.
type ManagedAccount struct {
	Account
	Email        string `json:"email,omitempty"`
	PendingEmail string `json:"pendingEmail,omitempty"`
}

func (r Record) Managed() ManagedAccount {
	return ManagedAccount{Account: r.Public(), Email: r.Email, PendingEmail: r.PendingEmail}
}

type List struct {
	Items    []ManagedAccount `json:"items"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	Total    int64            `json:"total"`
	Stats    Stats            `json:"stats"`
}
type Create struct {
	LoginName    string `json:"loginName"`
	DisplayName  string `json:"displayName"`
	Role         string `json:"role"`
	ClientAccess *bool  `json:"clientAccess"`
	Email        string `json:"email"`
}
type Patch struct {
	DisplayName        *string `json:"displayName"`
	Role               *string `json:"role"`
	ClientAccess       *bool   `json:"clientAccess"`
	Enabled            *bool   `json:"enabled"`
	MustChangePassword *bool   `json:"mustChangePassword"`
}

func (p Patch) Apply(r *Record) error {
	if p == (Patch{}) {
		return Invalid
	}
	if p.Role != nil {
		if *p.Role != "user" && *p.Role != "admin" {
			return Invalid
		}
		r.Role = *p.Role
	}
	if p.DisplayName != nil {
		name, err := DisplayName(*p.DisplayName)
		if err != nil {
			return err
		}
		r.DisplayName = name
	}
	if p.Enabled != nil {
		r.Enabled = *p.Enabled
	}
	if p.ClientAccess != nil {
		r.ClientAccess = *p.ClientAccess
	}
	if p.MustChangePassword != nil {
		if r.PasswordKind != "regular" {
			return Invalid
		}
		r.MustChangePassword = *p.MustChangePassword
	}
	return nil
}

type Issued struct {
	ID         string    `json:"id"`
	LoginName  string    `json:"loginName"`
	Password   string    `json:"password"`
	ExpiresAt  time.Time `json:"expiresAt"`
	Uses       int       `json:"uses"`
	EmailSent  bool      `json:"emailSent"` // Legacy creation flag, always false.
	DeliveryID string    `json:"deliveryId,omitempty"`
}
type Session struct {
	State         string     `json:"state"`
	Account       *Account   `json:"account,omitempty"`
	RemainingUses *int       `json:"remainingUses,omitempty"`
	ExpiresAt     *time.Time `json:"expiresAt"`
	Token         string     `json:"-"`
	Remember      bool       `json:"-"`
}
type Challenge struct {
	ID, AccountID, EmailSnapshot, Purpose, SecretHash string
	// The profile form only commits the address on save. This flag selects
	// its verification scope at issuance and is not a database column.
	ForProfile bool `gorm:"-"`
}
type Mutation struct {
	Action, ID, Hash string
	Revision         int64
	Create           Create
	Patch            Patch
}
type PasswordUpdate struct {
	CodeID                                            string
	Actor                                             Actor
	Source, AccountID, Hash, OldHash, Link, RequestID string
	SetupDigest, SessionDigest                        []byte
}
