package transport

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/domain"
	"io"
	"net/http"
	"slices"
	"strings"
)

type Gateway struct{ Client *http.Client }
type session struct {
	Gateway
	url, version, id string
	headers          map[string]string
}
type rpc struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}

const invalid domain.Failure = "probe_invalid"

func decodeResult(resp *http.Response, id int, out any) error {
	var message rpc
	reader := io.LimitReader(resp.Body, 1<<20)
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 4096), 1<<20)
		var data []string
		for scanner.Scan() {
			line := scanner.Text()
			if value, ok := strings.CutPrefix(line, "data:"); ok {
				data = append(data, value)
				continue
			}
			if line != "" || len(data) == 0 {
				continue
			}
			message = rpc{}
			if json.Unmarshal([]byte(strings.Join(data, "\n")), &message) == nil && message.ID == id {
				break
			}
			data = nil
		}
	} else if json.NewDecoder(reader).Decode(&message) != nil {
		return invalid
	}
	if message.JSONRPC != "2.0" || message.ID != id || message.Error != nil || json.Unmarshal(message.Result, out) != nil {
		return invalid
	}
	return nil
}
func (s *session) request(ctx context.Context, method string, id int, params any, out any) error {
	body, _ := json.Marshal(struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int    `json:"id,omitempty"`
		Method  string `json:"method"`
		Params  any    `json:"params,omitempty"`
	}{"2.0", id, method, params})
	verb := "POST"
	if method == "" {
		verb = "DELETE"
		body = nil
	}
	req, err := http.NewRequestWithContext(ctx, verb, s.url, bytes.NewReader(body))
	if err != nil {
		return domain.Invalid
	}
	for k, v := range s.headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if s.id != "" {
		req.Header.Set("Mcp-Session-Id", s.id)
	}
	if s.version != "" {
		req.Header.Set("MCP-Protocol-Version", s.version)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return domain.Failure("probe_failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 && id == 1 && strings.HasPrefix(strings.ToLower(resp.Header.Get("WWW-Authenticate")), "bearer") {
		return domain.Failure("oauth_challenge")
	}
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return domain.Failure("probe_auth")
	}
	if resp.StatusCode/100 != 2 {
		return domain.Failure("probe_failed")
	}
	if id == 0 {
		return nil
	}
	if id == 1 {
		s.id = resp.Header.Get("Mcp-Session-Id")
	}
	return decodeResult(resp, id, out)
}

// Probe lists tool names only. It never calls a tool or follows a redirect.
func (g Gateway) Probe(ctx context.Context, url string, headers map[string]string) ([]string, error) {
	s := session{Gateway: g, url: url, headers: headers}
	var init struct {
		ProtocolVersion string
		Capabilities    map[string]json.RawMessage
	}
	params := map[string]any{"protocolVersion": "2025-11-25", "capabilities": struct{}{}, "clientInfo": map[string]string{"name": "1Panel DSH", "version": "1.0.0"}}
	if err := s.request(ctx, "initialize", 1, params, &init); err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"2025-11-25", "2025-06-18", "2025-03-26"}, init.ProtocolVersion) || init.Capabilities == nil {
		return nil, invalid
	}
	s.version = init.ProtocolVersion
	if s.id != "" {
		defer s.request(ctx, "", 0, nil, nil)
	}
	if err := s.request(ctx, "notifications/initialized", 0, nil, nil); err != nil {
		return nil, err
	}
	names := []string{}
	if init.Capabilities["tools"] == nil {
		return names, nil
	}
	query := map[string]string{}
	for i := 2; i < 12; i++ {
		var list struct {
			Tools      []struct{ Name string }
			NextCursor string
		}
		if err := s.request(ctx, "tools/list", i, query, &list); err != nil {
			return nil, err
		}
		if list.Tools == nil {
			return nil, invalid
		}
		for _, t := range list.Tools {
			if t.Name == "" || len(t.Name) > 256 {
				return nil, invalid
			}
			names = append(names, t.Name)
		}
		if list.NextCursor == "" {
			return names, nil
		}
		query["cursor"] = list.NextCursor
	}
	return nil, invalid
}
