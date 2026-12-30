package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

var Conflict = errors.New("config changed")
var Denied = errors.New("invalid credential selection")

type Resource struct {
	ID          string            `json:"id"`
	Kind        string            `json:"kind"`
	Key         string            `json:"key"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Revision    int64             `json:"revision"`
	Version     string            `json:"version,omitempty"`
	VersionID   string            `json:"versionId,omitempty"`
	Range       string            `json:"clientVersionRange,omitempty"`
	Config      json.RawMessage   `json:"config"`
	Refs        map[string]string `json:"refs,omitempty"`
	Artifacts   json.RawMessage   `json:"artifacts,omitempty"`
}
type Snapshot struct {
	Instance   string     `json:"instanceId"`
	Subject    string     `json:"subjectId"`
	Complete   bool       `json:"complete"`
	Providers  []Resource `json:"providers"`
	Extensions []Resource `json:"extensions"`
	Refs       []string   `json:"credentialRefs"`
}
type Batch struct {
	Config []byte
	Digest string
	Values map[string]string
}
type Request struct {
	Digest string   `json:"sha256"`
	Refs   []string `json:"refs"`
}
type Source func(context.Context, string, Request) (Batch, error)
type Download func(context.Context, string, string, string) ([]byte, error)
type Receipt func(context.Context, string, string, string, string, string) error

func Digest(data []byte) string {
	d := sha256.Sum256(data)
	return hex.EncodeToString(d[:])
}
