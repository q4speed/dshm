package unit_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/transport"
)

type upstreamReply func(*http.Request) (*http.Response, error)

func (r upstreamReply) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }

func TestProbeProtocols(t *testing.T) {
	for _, tc := range []struct {
		api, path, payload string
		status             int
		code               string
	}{
		{"", "/models", `{"data":[{"id":"m"},{"id":"m"},{"id":"  "},{"id":"token-value"}]}`, 200, ""},
		{"openai-completions", "/chat/completions", `{"choices":[{"message":{"role":"assistant","content":"private"}}]}`, 200, ""},
		{"openai-responses", "/responses", `{"status":"completed","output":[{"type":"message"}]}`, 200, ""},
		{"openai-responses", "/responses", `{"status":"failed","error":{"message":"private"}}`, 200, "upstream_invalid"},
		{"openai-completions", "/chat/completions", `{"choices":[]}`, 200, "upstream_invalid"},
		{"", "/models", `{"data":[]}`, 200, "no_models"},
		{"", "/models", `{"data":[{"id":"m"}]}`, 401, "upstream_auth"},
		{"", "/models", "not-json", 200, "upstream_invalid"},
		{"", "/models", "private", 429, "upstream_rate_limit"},
		{"", "/models", "private", 302, "upstream_rejected"},
	} {
		t.Run(tc.path+tc.code, func(t *testing.T) {
			g := transport.NewGateway()
			g.Client.Transport = upstreamReply(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path != "/gateway/v1"+tc.path || r.Header.Get("Authorization") != "Bearer token-value" {
					t.Fatal("endpoint or auth mismatch")
				}
				if tc.api != "" {
					var data map[string]any
					if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&data) != nil || data["model"] != "m" {
						t.Fatal("inference body")
					}
					if tc.api == "openai-responses" && (data["input"] == nil || data["store"] != false || data["max_output_tokens"] == nil) {
						t.Fatal("responses")
					}
					if tc.api == "openai-completions" && (data["messages"] == nil || data["max_tokens"] == nil) {
						t.Fatal("completions")
					}
				} else if r.Method != "GET" {
					t.Fatal("discovery should be read-only")
				}
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {"https://unrelated.invalid/"}}, Body: io.NopCloser(strings.NewReader(tc.payload))}, nil
			})
			in := domain.Probe{BaseURL: "https://gateway.example/gateway/v1/", API: tc.api}
			if tc.api != "" {
				in.Model = "m"
			}
			out, err := g.Call(t.Context(), in, "token-value")
			if tc.code != "" {
				if err == nil || err.Error() != tc.code {
					t.Fatalf("wrong controlled error: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.api == "" && (len(out.Items) != 1 || out.Items[0] != "m") {
				t.Fatal("expected one unique model")
			}
			data, _ := json.Marshal(out)
			if strings.Contains(string(data), "private") || strings.Contains(string(data), "token-value") {
				t.Fatal("exposed upstream data")
			}
		})
	}
}
func TestDisallowLocalAndLinkLocal(t *testing.T) {
	for _, base := range []string{"http://127.0.0.1", "http://[::1]", "http://169.254.169.254", "http://100.100.100.200"} {
		_, err := transport.NewGateway().Call(t.Context(), domain.Probe{BaseURL: base}, "")
		if err != domain.Failure("endpoint_blocked") {
			t.Errorf("unexpected result: %v", err)
		}
	}
}
