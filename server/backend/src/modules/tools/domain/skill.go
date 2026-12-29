package domain

import (
	"encoding/json"
	"go.yaml.in/yaml/v3"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

type Upload struct {
	Kind, Key, Version string
	Folder             bool
	Files              map[string][]byte
}

func PathOK(p string) bool {
	if len(p) > 1024 || !utf8.ValidString(p) || strings.ContainsAny(p, "\\:") || strings.IndexFunc(p, func(r rune) bool { return r < 32 }) >= 0 {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if slices.Contains([]string{"", ".", "..", "__proto__", "prototype", "constructor"}, part) || strings.TrimRight(part, " .") != part {
			return false
		}
	}
	return true
}

var front = regexp.MustCompile(`(?s)^---[ \t]*\n(.*?)\n---[ \t]*(?:\n|$)(.*)$`)
var heading = regexp.MustCompile(`(?m)^#[ \t]+(.+)$`)
var skillKey = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")

func flag(v any, def bool) (bool, error) {
	if v == nil {
		return def, nil
	}
	switch v {
	case true, 1, "yes", "true", "on", "1":
		return true, nil
	case false, 0, "false", "no", "off", "0":
		return false, nil
	}
	return false, Package
}
func Skill(files map[string][]byte) (Item, error) {
	var x Item
	total := 0
	if len(files) > 200 {
		return x, Package
	}
	for path, b := range files {
		total += len(b)
		if total > 4<<20 || !PathOK(path) || strings.HasPrefix(path, ".") || strings.Contains(path, "/.") || strings.HasSuffix(path, "/SKILL.md") || !utf8.Valid(b) || strings.IndexByte(string(b), 0) >= 0 {
			return x, Package
		}
	}
	parts := front.FindStringSubmatch(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(files["SKILL.md"])))
	if len(parts) != 3 || strings.TrimSpace(parts[2]) == "" || len(parts[1]) > 128<<10 {
		return x, Package
	}
	var meta map[string]any
	if yaml.Unmarshal([]byte(parts[1]), &meta) != nil {
		return x, Package
	}
	key, _ := meta["name"].(string)
	desc, _ := meta["description"].(string)
	if !skillKey.MatchString(key) || len(key) > 128 || strings.TrimSpace(desc) == "" {
		return x, Package
	}
	if _, ok := meta["metadata"].(map[string]any); !ok && meta["metadata"] != nil {
		return x, Package
	}
	for _, key := range []string{"userInvocable", "disableModelInvocation", "modelInvocable"} {
		if _, exists := meta[key]; exists {
			return x, Package
		}
	}
	when, ok := meta["whenToUse"].(string)
	if !ok && meta["whenToUse"] != nil {
		return x, Package
	}
	disable, err := flag(meta["disable-model-invocation"], false)
	if err != nil {
		return x, err
	}
	user, err := flag(meta["user-invocable"], true)
	if err != nil {
		return x, err
	}
	x = New("skill", "imported", key)
	x.Name = key
	x.Description = strings.TrimSpace(desc)
	if h := heading.FindStringSubmatch(parts[2]); len(h) > 1 && strings.TrimSpace(h[1]) != "" {
		x.Name = strings.TrimSpace(h[1])
	}
	cfg := map[string]any{"entryFile": "SKILL.md", "disable-model-invocation": disable, "user-invocable": user, "whenToUse": when}
	if meta["metadata"] != nil {
		cfg["metadata"] = meta["metadata"]
	}
	x.Config, err = json.Marshal(cfg)
	if err != nil {
		return x, Package
	}
	return x, nil
}
