// Package dbdev manages development-only schema drafts. The release binary
// never imports this package. Only Prepare persists the draft.
package dbdev

import (
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

//go:embed schema.sql
var draft string

// Simple, trusted project DDL only. Reject accidental transaction control,
// schema-qualified destinations and writes to Goose's bookkeeping table.
var create = regexp.MustCompile(`(?i)^CREATE\s+(?:TABLE\s+[a-z_][a-z0-9_]*\s*\(|(?:UNIQUE\s+)?INDEX\s+[a-z_][a-z0-9_]*\s+ON\s+[a-z_][a-z0-9_]*\s*\()`)

func Statements() ([]string, error) { return Parse(draft) }

func Parse(input string) ([]string, error) {
	var lines []string
	for _, line := range strings.Split(input, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		lines = append(lines, line)
	}
	var result []string
	for _, raw := range strings.Split(strings.Join(lines, "\n"), ";") {
		text := strings.TrimSpace(raw)
		if text == "" {
			continue
		}
		if !create.MatchString(text) || strings.Contains(strings.ToLower(text), "goose_db_version") {
			return nil, fmt.Errorf("draft statement %d: expected unqualified CREATE TABLE or CREATE INDEX", len(result)+1)
		}
		result = append(result, text)
	}
	if len(result) == 0 {
		return nil, errors.New("empty development draft")
	}
	return result, nil
}
