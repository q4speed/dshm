package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/models/domain"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// The administrator can configure private gateways. Check the resolved socket
// address (including after DNS resolution) and never forward credentials on redirects.
func upstreamClient() *http.Client {
	d := net.Dialer{Timeout: 4 * time.Second}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.MaxResponseHeaderBytes = 64 << 10
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(addr)
		if e != nil {
			return nil, e
		}
		ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if e != nil {
			return nil, e
		}
		for _, ip := range ips {
			ip = ip.Unmap()
			if !ip.IsGlobalUnicast() || ip.IsLoopback() || ip == netip.MustParseAddr("100.100.100.200") {
				continue
			}
			c, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return c, nil
			}
			e = err
		}
		if e == nil {
			e = domain.Failure("endpoint_blocked")
		}
		return nil, e
	}
	return &http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

type Gateway struct{ Client *http.Client }

func (g Gateway) Call(ctx context.Context, p domain.Probe, key string) (out domain.Report, err error) {
	method, path := http.MethodGet, "/models"
	var body []byte
	if p.Model != "" {
		method = http.MethodPost
		prompt := "Reply with OK."
		if p.API == "openai-responses" {
			path = "/responses"
			body, err = json.Marshal(map[string]any{"model": p.Model, "input": prompt, "max_output_tokens": 32, "store": false})
		} else {
			path = "/chat/completions"
			body, err = json.Marshal(map[string]any{"model": p.Model, "messages": []map[string]string{{"role": "user", "content": prompt}}, "max_tokens": 32, "stream": false})
		}
		if err != nil {
			return out, err
		}
	}
	req, e := http.NewRequestWithContext(ctx, method, strings.TrimRight(p.BaseURL, "/")+path, bytes.NewReader(body))
	if e != nil {
		return out, domain.Invalid("baseURL")
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	start := time.Now()
	resp, e := g.Client.Do(req)
	if e != nil {
		return out, networkError(e)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 401, 403:
		return out, domain.Failure("upstream_auth")
	case 404, 405:
		return out, domain.Failure("upstream_not_found")
	case 429:
		return out, domain.Failure("upstream_rate_limit")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, domain.Failure("upstream_rejected")
	}
	const limit = 4 << 20
	data, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if e != nil {
		return out, networkError(e)
	}
	out.Elapsed = time.Since(start).Milliseconds()
	var payload struct {
		Error any `json:"error"`
		Data  []struct {
			ID string `json:"id"`
		} `json:"data"`
		Choices []struct {
			Message *struct {
				Role string `json:"role"`
			} `json:"message"`
		} `json:"choices"`
		Status string `json:"status"`
		Output []struct {
			Type string `json:"type"`
		} `json:"output"`
	}
	invalid := domain.Failure("upstream_invalid")
	if len(data) > limit || json.Unmarshal(data, &payload) != nil || payload.Error != nil {
		return out, invalid
	}
	if p.Model == "" {
		if payload.Data == nil {
			return out, invalid
		}
		seen := map[string]bool{}
		for _, m := range payload.Data {
			id := strings.TrimSpace(m.ID)
			if domain.ValidModelKey(id) && !seen[id] && (key == "" || !strings.Contains(id, key)) {
				out.Items = append(out.Items, id)
				seen[id] = true
			}
		}
		if len(out.Items) == 0 {
			return out, domain.Failure("no_models")
		}
	} else if p.API == "openai-responses" {
		if (payload.Status != "completed" && payload.Status != "incomplete") || len(payload.Output) == 0 || payload.Output[0].Type == "" {
			return out, invalid
		}
	} else if len(payload.Choices) == 0 || payload.Choices[0].Message == nil || payload.Choices[0].Message.Role != "assistant" {
		return out, invalid
	}
	return out, nil
}

func networkError(e error) error {
	if errors.Is(e, domain.Failure("endpoint_blocked")) {
		return domain.Failure("endpoint_blocked")
	}
	var n net.Error
	if errors.As(e, &n) && n.Timeout() {
		return domain.Failure("upstream_timeout")
	}
	return domain.Failure("upstream_unavailable")
}

func NewGateway() Gateway { return Gateway{Client: upstreamClient()} }
