// Package domain defines instance-wide settings and validation.
package domain

import (
	"errors"
	"net"
	"net/mail"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	Stale    = errors.New("stale_revision")
	Delivery = errors.New("mail_unavailable")
	Invalid  = errors.New("validation_failed")
)

type FieldError string

func (f FieldError) Error() string { return "invalid " + string(f) }

type Actor struct{ ID, Request string }
type Login struct {
	Permanent bool `json:"permanent"`
	Days      *int `json:"days,omitempty"`
}
type LoginView struct {
	Login
	Revision int64 `json:"revision"`
}

func FromDays(days int, rev int64) LoginView {
	v := LoginView{Revision: rev}
	if days == 0 {
		v.Permanent = true
	} else {
		v.Days = &days
	}
	return v
}
func (l Login) Value() (int, error) {
	if l.Permanent && l.Days == nil {
		return 0, nil
	}
	if l.Permanent || l.Days == nil || *l.Days < 1 || *l.Days > 2900000 {
		return 0, FieldError("days")
	}
	return *l.Days, nil
}

type Mail struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Encryption string `json:"encryption"`
	Sender     string `json:"sender"`
	Username   string `json:"username"`
	PublicURL  string `json:"publicUrl"`
	Password   string `json:"password,omitempty"`
}
type MailView struct {
	Mail
	PasswordSet bool  `json:"passwordSet"`
	Mailpit     bool  `json:"mailpit,omitempty"`
	Revision    int64 `json:"revision"`
}
type StoredMail struct {
	Mail
	SecretID          string `json:"-"`
	EncryptedPassword []byte `json:"-"`
	Revision          int64
}

func (s StoredMail) View() MailView {
	m := s.Mail
	m.Password = ""
	return MailView{Mail: m, PasswordSet: len(s.EncryptedPassword) > 0, Revision: s.Revision}
}
func (m Mail) SameRelay(old Mail) bool {
	return m.Host == old.Host && m.Port == old.Port && m.Encryption == old.Encryption && m.Username == old.Username
}

var label = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func hostValid(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	for _, part := range strings.Split(host, ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	return true
}
func (m *Mail) Validate() error {
	m.Host = strings.ToLower(strings.TrimSpace(m.Host))
	m.Sender = strings.TrimSpace(m.Sender)
	m.Username = strings.TrimSpace(m.Username)
	// Compatibility with earlier v1 forms. The address is not used or saved.
	m.PublicURL = ""
	if !hostValid(m.Host) {
		return FieldError("host")
	}
	if m.Port < 1 || m.Port > 65535 {
		return FieldError("port")
	}
	if m.Encryption != "TLS" && m.Encryption != "STARTTLS" {
		return FieldError("encryption")
	}
	from, err := mail.ParseAddress(m.Sender)
	if err != nil || from.Address != m.Sender || len(m.Sender) > 254 || strings.Count(m.Sender, "@") != 1 || strings.IndexFunc(m.Sender, unicode.IsSpace) >= 0 {
		return FieldError("sender")
	}
	if utf8.RuneCountInString(m.Username) > 254 || strings.ContainsAny(m.Username, "\r\n\x00") {
		return FieldError("username")
	}
	if m.Username == "" && m.Password != "" || utf8.RuneCountInString(m.Password) > 1024 || strings.ContainsRune(m.Password, 0) {
		return FieldError("password")
	}
	return nil
}
