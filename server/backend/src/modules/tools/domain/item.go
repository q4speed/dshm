package domain

import (
	"encoding/json"
	"github.com/google/uuid"
)

type Failure string

func (f Failure) Error() string { return string(f) }

const (
	Invalid    Failure = "extension_invalid"
	Conflict   Failure = "revision_conflict"
	Protected  Failure = "extension_protected"
	Missing    Failure = "not_found"
	Duplicate  Failure = "extension_exists"
	Credential Failure = "credential_unavailable"
	Package    Failure = "package_invalid"
)

type Actor struct{ ID, Request string }
type Secret struct {
	ID, KeyID  string
	Ciphertext []byte
}
type Artifact struct {
	Role    string `json:"role"`
	Path    string `json:"path"`
	FileKey string `json:"fileKey"`
	Size    int    `json:"size"`
	SHA256  string `json:"sha256"`
}
type Icon struct {
	Type  string    `json:"type"`
	Name  string    `json:"name,omitempty"`
	Color string    `json:"color,omitempty"`
	Src   string    `json:"src,omitempty"`
	File  *Artifact `json:"file,omitempty"`
}
type Item struct {
	Filename    string            `json:"filename,omitempty"`
	ID          string            `json:"extensionId"`
	VersionID   string            `json:"versionId"`
	Kind        string            `json:"kind"`
	Origin      string            `json:"origin"`
	Key         string            `json:"nativeKey"`
	Version     string            `json:"version"`
	Enabled     bool              `json:"enabled"`
	Revision    int64             `json:"revision"`
	Published   int64             `json:"publishedAt"`
	Name        string            `json:"displayName"`
	Description string            `json:"description"`
	ClientRange string            `json:"clientVersionRange"`
	Icon        *Icon             `json:"icon,omitempty"`
	Config      json.RawMessage   `json:"config"`
	Size        int               `json:"sizeBytes"`
	Configured  []string          `json:"configuredSlots,omitempty"`
	Files       map[string]string `json:"files,omitempty"`
	Artifacts   []Artifact        `json:"-"`
	Secrets     map[string]Secret `json:"-"`
}

func (x Item) BuiltIn() bool { return x.Origin == "builtin" || x.Origin == "preinstalled" }
func ID() string             { return uuid.Must(uuid.NewV7()).String() }
func New(kind, origin, key string) Item {
	return Item{ID: ID(), VersionID: ID(), Key: key, Kind: kind, Origin: origin, Version: "1.0.0", ClientRange: "1.x", Enabled: kind != "connector", Artifacts: []Artifact{}}
}
func ValidID(id string) bool {
	v, e := uuid.Parse(id)
	return e == nil && id == v.String() && v != uuid.Nil
}
