package domain

import (
	"github.com/google/uuid"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var providerKey = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
var secret = regexp.MustCompile(`^[\x21-\x7E]+$`)
var env = regexp.MustCompile(`^[A-Z][A-Z0-9_]*=[^=]`)

const safe = 9007199254740991

func ValidID(id string) bool {
	u, e := uuid.Parse(id)
	return e == nil && u.String() == id && u.Version() == 7
}
func PresetName(key string) string {
	for _, p := range directory.Entries {
		if p.ID == key {
			return p.Name
		}
	}
	return ""
}

func Endpoint(kind, key, api, base string) error {
	if len(key) > 128 || !providerKey.MatchString(key) {
		return Invalid("providerKey")
	}
	switch kind {
	case "custom":
		if slices.Contains(directory.Reserved, key) {
			return Taken
		}
	case "catalog":
		i := slices.IndexFunc(directory.Entries, func(c Preset) bool { return c.ID == key })
		if i < 0 || directory.Entries[i].API != api {
			return Invalid("providerKey")
		}
	default:
		return Invalid("kind")
	}
	if api != "openai-completions" && api != "openai-responses" {
		return Invalid("api")
	}
	u, e := url.Parse(base)
	if e != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || len(base) > 2048 || strings.ContainsAny(base, "?#\\") || strings.IndexFunc(base, unicode.IsSpace) >= 0 || strings.HasSuffix(u.Host, ":") {
		return Invalid("baseURL")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return Invalid("baseURL")
		}
	}
	return nil
}
func KeyAction(action, value string) error {
	switch action {
	case "replace":
		if len(value) > 8192 || !secret.MatchString(value) || env.MatchString(value) {
			return Invalid("apiKey")
		}
	case "keep", "clear":
		if value != "" {
			return Invalid("apiKey")
		}
	default:
		return Invalid("keyAction")
	}
	return nil
}
func ValidModelKey(id string) bool {
	return id != "" && id == strings.TrimSpace(id) && utf8.RuneCountInString(id) <= 512 && strings.IndexFunc(id, unicode.IsControl) < 0
}

func (r *Retry) valid() bool {
	if r == nil {
		return true
	}
	if r.Mode != "normal" && r.Mode != "always" || r.Mode == "always" && (r.Max != nil || r.Codes != nil) {
		return false
	}
	if r.Max != nil && (*r.Max < 0 || *r.Max > safe) || r.Codes != nil && len(r.Codes) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, code := range r.Codes {
		if strings.TrimSpace(code) == "" || seen[code] {
			return false
		}
		seen[code] = true
	}
	if b := r.Backoff; b != nil {
		min, max, j := 500.0, 10000.0, 0.1
		if b.Initial != nil {
			min = *b.Initial
		}
		if b.Max != nil {
			max = *b.Max
		}
		if b.Jitter != nil {
			j = *b.Jitter
		}
		return min > 0 && min <= max && max <= 2147483647 && j >= 0 && j <= 1
	}
	return true
}
func (m Model) valid() bool {
	if !ValidModelKey(m.ID) {
		return false
	}
	for _, n := range []*int64{m.Context, m.Max} {
		if n != nil && (*n <= 0 || *n > safe) {
			return false
		}
	}
	if len(m.Input) < 1 || len(m.Input) > 2 {
		return false
	}
	for i, t := range m.Input {
		if t != "text" && t != "image" || i > 0 && m.Input[0] == t {
			return false
		}
	}
	if m.Efforts != nil {
		anyLevel := false
		for k, v := range m.Efforts {
			switch k {
			case "off":
				if v != nil {
					return false
				}
			case "minimal", "low", "medium", "high", "xhigh", "max":
				if v == nil || strings.TrimSpace(*v) == "" {
					return false
				}
				anyLevel = true
			default:
				return false
			}
		}
		return anyLevel
	}
	return true
}

// Reconcile matches stable UUIDs, never positions. Every omitted existing row must
// be explicitly removed. A changed upstream ID represents a new billing identity.
func (c *Config) Reconcile(old []Model, removed []string) error {
	if !c.Retry.valid() {
		return Invalid("config/retryPolicy")
	}
	if len(c.Models) == 0 {
		return Invalid("config/models")
	}
	remaining := make(map[string]string, len(old))
	byKey := make(map[string]string, len(old))
	for _, m := range old {
		remaining[m.UUID] = m.ID
		byKey[m.ID] = m.UUID
	}
	for _, id := range removed {
		if _, ok := remaining[id]; !ok {
			return Invalid("removedModelIds")
		}
		delete(remaining, id)
	}
	keys := map[string]bool{}
	for i := range c.Models {
		m := &c.Models[i]
		field := "config/models/" + strconv.Itoa(i)
		m.ID = strings.TrimSpace(m.ID)
		m.Name = strings.TrimSpace(m.Name)
		if !m.valid() || keys[m.ID] {
			return Invalid(field)
		}
		keys[m.ID] = true
		if m.UUID != "" {
			prevID, ok := remaining[m.UUID]
			if !ok {
				return Invalid(field + "/uuid")
			}
			delete(remaining, m.UUID)
			if prevID != m.ID {
				m.UUID = ""
			}
		}
		if id, ok := byKey[m.ID]; ok && id != m.UUID {
			return Invalid(field + "/uuid")
		}
		if m.UUID == "" {
			id, e := uuid.NewV7()
			if e != nil {
				return e
			}
			m.UUID = id.String()
		}
	}
	if len(remaining) > 0 {
		return Invalid("removedModelIds")
	}
	return nil
}
func (p Provider) CanEnable() bool {
	return ((p.Kind == "custom" && p.AuthMode == "none" && !p.HasKey) || (p.AuthMode == "apiKey" && p.HasKey)) && slices.ContainsFunc(p.Config.Models, func(m Model) bool { return m.Enabled })
}
