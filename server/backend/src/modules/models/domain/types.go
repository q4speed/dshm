// Package domain defines the DSH provider aggregate and its management identifiers.
package domain

import (
	_ "embed"
	"encoding/json"
	"time"
)

//go:embed catalog.json
var Catalog json.RawMessage

type Preset struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	API  string `json:"api"`
}

var directory struct {
	Reserved []string `json:"reservedIds"`
	Entries  []Preset `json:"catalog"`
}

func init() {
	if err := json.Unmarshal(Catalog, &directory); err != nil {
		panic(err)
	}
}

type Backoff struct {
	Initial *float64 `json:"initialDelayMs,omitempty"`
	Max     *float64 `json:"maxDelayMs,omitempty"`
	Jitter  *float64 `json:"jitterRatio,omitempty"`
}
type Retry struct {
	Mode    string   `json:"mode"`
	Max     *int64   `json:"maxRetries,omitempty"`
	Codes   []string `json:"retryableCodes,omitempty"`
	Backoff *Backoff `json:"backoff,omitempty"`
}

type Model struct {
	UUID        string             `json:"uuid,omitempty"`
	ID          string             `json:"id"`
	Enabled     bool               `json:"enabled"`
	Name        string             `json:"name,omitempty"`
	Context     *int64             `json:"contextWindow,omitempty"`
	Max         *int64             `json:"maxTokens,omitempty"`
	Input       []string           `json:"input"`
	Efforts     map[string]*string `json:"reasoningEfforts,omitempty"`
	Description string             `json:"description,omitempty"`
	Prompt      string             `json:"systemPromptUpdate,omitempty"`
	Tool        string             `json:"toolUpdate,omitempty"`
}
type Config struct {
	API     string  `json:"api"`
	BaseURL string  `json:"baseURL"`
	Retry   *Retry  `json:"retryPolicy,omitempty"`
	Models  []Model `json:"models"`
}

type Provider struct {
	KeyInUse bool            `json:"-"`
	ID       string          `json:"providerId"`
	Key      string          `json:"providerKey"`
	Kind     string          `json:"kind"`
	Name     string          `json:"displayName"`
	Enabled  bool            `json:"enabled"`
	Config   Config          `json:"config"`
	HasKey   bool            `json:"hasKey"`
	Revision int64           `json:"revision"`
	Created  time.Time       `json:"createdAt"`
	Updated  time.Time       `json:"updatedAt"`
	Stored   json.RawMessage `json:"-"`
	SecretID string          `json:"-"`
	AuthMode string          `json:"-"`
	Cipher   []byte          `json:"-"`
	KeyID    string          `json:"-"`
}
type List struct {
	Page    int        `json:"page"`
	Size    int        `json:"pageSize"`
	Total   int        `json:"total"`
	Items   []Provider `json:"items"`
	Count   int        `json:"providerCount"`
	Enabled int        `json:"enabledCount"`
	Keys    []string   `json:"providerKeys"`
}
type Filter struct {
	Page, Size            int
	Keyword, Status, Sort string
}
type Actor struct{ ID, Request string }
type Change struct {
	Key       string   `json:"providerKey"`
	Kind      string   `json:"kind"`
	Name      string   `json:"displayName"`
	Enabled   bool     `json:"enabled"`
	Config    Config   `json:"config"`
	KeyAction string   `json:"keyAction"`
	Secret    string   `json:"apiKey,omitempty"`
	Removed   []string `json:"removedModelIds,omitempty"`
}
type Probe struct {
	ProviderID string `json:"providerId,omitempty"`
	Key        string `json:"providerKey"`
	Kind       string `json:"kind"`
	API        string `json:"api"`
	BaseURL    string `json:"baseURL"`
	KeyAction  string `json:"keyAction"`
	Secret     string `json:"apiKey,omitempty"`
	Model      string `json:"modelKey,omitempty"`
}
type Report struct {
	Items   []string `json:"items,omitempty"`
	Elapsed int64    `json:"elapsedMs"`
}
type Problem struct{ Code, Field string }

func (p Problem) Error() string    { return p.Code }
func Invalid(field string) Problem { return Problem{"validation_failed", field} }
func Failure(code string) Problem  { return Problem{Code: code} }

var (
	NotFound    = Failure("not_found")
	Stale       = Failure("revision_conflict")
	Taken       = Problem{"provider_key_taken", "providerKey"}
	MissingKey  = Problem{"api_key_required", "apiKey"}
	Changed     = Problem{"new_key_required", "apiKey"}
	Unavailable = Failure("credential_unavailable")
)
