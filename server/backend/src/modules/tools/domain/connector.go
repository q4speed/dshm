package domain

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

type OAuth struct {
	ClientID      string `json:"clientId,omitempty"`
	Scope         string `json:"scope,omitempty"`
	Request       *int32 `json:"requestTimeoutMs,omitempty"`
	Authorization *int32 `json:"authorizationTimeoutMs,omitempty"`
}
type Reconnect struct {
	Enabled  *bool  `json:"enabled,omitempty"`
	Initial  *int32 `json:"initialDelayMs,omitempty"`
	Max      *int32 `json:"maxDelayMs,omitempty"`
	Attempts *int32 `json:"maxAttempts,omitempty"`
}
type MCP struct {
	Transport   string            `json:"transport"`
	URL         string            `json:"url,omitempty"`
	Auth        string            `json:"auth,omitempty"`
	OAuth       *OAuth            `json:"oauth,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	Cwd         string            `json:"cwd,omitempty"`
	Sources     map[string]string `json:"credentialSources,omitempty"`
	ToolLoading string            `json:"toolLoading,omitempty"`
	Startup     *int32            `json:"startupTimeoutMs,omitempty"`
	ToolCall    *int32            `json:"toolCallTimeoutMs,omitempty"`
	Close       *int32            `json:"closeTimeoutMs,omitempty"`
	Reconnect   *Reconnect        `json:"reconnect,omitempty"`
}
type Connector struct {
	Key         string            `json:"nativeKey"`
	Name        string            `json:"displayName"`
	Description string            `json:"description"`
	Icon        *Icon             `json:"icon,omitempty"`
	Config      MCP               `json:"config"`
	Inputs      map[string]string `json:"secrets,omitempty"`
}

var (
	nameRE    = regexp.MustCompile("^[A-Za-z0-9_-]{1,32}$")
	oauthRE   = regexp.MustCompile("^[a-z][a-z0-9-]*$")
	fieldRE   = regexp.MustCompile("^[A-Za-z0-9_.-]{1,128}$")
	sensitive = regexp.MustCompile("(?i)authorization|cookie|secret|token|password|api[-_]?key")
	reference = regexp.MustCompile(`^\$\{credential:([a-zA-Z_][a-zA-Z_0-9]{0,191})\}$`)
	normalize = regexp.MustCompile("[^A-Z0-9_]")
)

func (m MCP) SameTarget(old MCP) bool {
	return m.Transport == old.Transport && m.URL == old.URL && m.Command == old.Command && slices.Equal(m.Args, old.Args) && m.Cwd == old.Cwd
}
func plain(s string) bool {
	return len(s) <= 8192 && !strings.ContainsAny(s, "\x00\r\n") && !strings.Contains(s, "${credential:")
}
func (m MCP) valid(name string) bool {
	if !nameRE.MatchString(name) || !slices.Contains([]string{"", "eager", "on-demand"}, m.ToolLoading) {
		return false
	}
	limits := []*int32{m.Startup, m.ToolCall, m.Close}
	if r := m.Reconnect; r != nil {
		initial, max := int32(500), int32(30000)
		if r.Initial != nil {
			initial = *r.Initial
		}
		if r.Max != nil {
			max = *r.Max
		}
		if r.Attempts != nil && *r.Attempts < 1 || initial > max {
			return false
		}
		limits = append(limits, r.Initial, r.Max)
	}
	if o := m.OAuth; o != nil {
		if !oauthRE.MatchString(name) || !plain(o.ClientID) || !plain(o.Scope) {
			return false
		}
		limits = append(limits, o.Request, o.Authorization)
	}
	for _, p := range limits {
		if p != nil && *p < 1 {
			return false
		}
	}
	if m.Transport == "stdio" {
		if strings.TrimSpace(m.Command) == "" || !plain(m.Command) || !plain(m.Cwd) || m.URL != "" || m.Auth != "" || len(m.Headers) > 0 || m.OAuth != nil || len(m.Args) > 128 {
			return false
		}
		for _, a := range m.Args {
			if !plain(a) || strings.TrimSpace(a) == "" {
				return false
			}
		}
		return true
	}
	if m.Transport != "streamable-http" || m.Command != "" || len(m.Args) > 0 || len(m.Env) > 0 || m.Cwd != "" || !plain(m.URL) || strings.ContainsAny(m.URL, " \t#") || !slices.Contains([]string{"none", "oauth", "token"}, m.Auth) || (m.OAuth != nil) != (m.Auth == "oauth") {
		return false
	}
	u, e := url.Parse(m.URL)
	if e != nil || u.User != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return false
	}
	for k := range q {
		if sensitive.MatchString(k) {
			return false
		}
	}
	return true
}

// Slots derives credential locations. Template names are local to a config and never select database records.
func (m MCP) Slots(name string) (map[string]string, error) {
	if !m.valid(name) {
		return nil, Invalid
	}
	local := m.Transport == "stdio"
	rows := m.Headers
	if local {
		rows = m.Env
	}
	if len(rows) > 128 {
		return nil, Invalid
	}
	slots := map[string]string{}
	seen := map[string]bool{}
	token := false
	for k, v := range rows {
		norm := normalize.ReplaceAllString(strings.ToUpper(k), "_")
		if !fieldRE.MatchString(k) || seen[norm] || slices.Contains([]string{"__jsExpr", "__proto__", "constructor", "prototype"}, k) {
			return nil, Invalid
		}
		seen[norm] = true
		lower := strings.ToLower(k)
		slot := "header:" + lower
		if local {
			slot = "env:" + k
		} else if slices.Contains([]string{"host", "content-length", "transfer-encoding", "connection", "upgrade", "proxy-authorization", "mcp-session-id", "mcp-protocol-version", "content-type", "accept"}, lower) {
			return nil, Invalid
		} else if lower == "authorization" && m.Auth != "none" {
			if m.Auth != "token" || !strings.HasPrefix(v, "Bearer ") {
				return nil, Invalid
			}
			v = strings.TrimPrefix(v, "Bearer ")
			slot = "bearer"
			token = true
		}
		match := reference.FindStringSubmatch(v)
		if match == nil {
			if sensitive.MatchString(k) || !plain(v) {
				return nil, Invalid
			}
			continue
		}
		ref := match[1]
		if slots[ref] != "" || m.Sources[ref] != "admin" && m.Sources[ref] != "user" {
			return nil, Invalid
		}
		slots[ref] = slot
	}
	if token != (m.Auth == "token") || len(m.Sources) != len(slots) {
		return nil, Invalid
	}
	return slots, nil
}
