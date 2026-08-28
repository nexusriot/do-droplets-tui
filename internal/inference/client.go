// Package inference talks to the DigitalOcean Gradient inference data planes.
//
// These live outside the control-plane API and use their own credentials, so
// none of it goes through internal/do:
//
//	Serverless inference  https://inference.do-ai.run/v1   — model access key
//	Batch inference       https://inference.do-ai.run/v1   — model access key
//	Agent inference       https://<agent-endpoint>/api/v1  — per-agent key
//
// The control-plane side of Gradient (agents, knowledge bases, evaluations,
// dedicated deployments, vector databases) is in internal/gradient.
//
// Every surface builds its request body through one builder that both the
// blocking and the streaming call share, so a parameter added for one is
// reachable from the other by construction.
package inference

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultBaseURL is the serverless inference endpoint.
const DefaultBaseURL = "https://inference.do-ai.run/v1"

// Default models per surface, matching what the DigitalOcean console offers.
const (
	DefaultChatModel      = "llama3.3-70b-instruct"
	DefaultMessagesModel  = "claude-opus-4-6"
	DefaultResponsesModel = "openai-gpt-oss-20b"
	DefaultEmbedModel     = "qwen3-embedding-0.6b"
	DefaultImageModel     = "openai-gpt-image-1"
)

type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

func New(modelAccessKey, baseURL string) (*Client, error) {
	modelAccessKey = strings.TrimSpace(modelAccessKey)
	if modelAccessKey == "" {
		return nil, fmt.Errorf("inference model_access_key not configured")
	}
	return &Client{
		baseURL: normalizeBase(baseURL),
		token:   modelAccessKey,
		// Streaming replies and image generation both run long.
		http: &http.Client{Timeout: 10 * time.Minute},
	}, nil
}

// BaseURL is the serverless endpoint this client posts to.
func (c *Client) BaseURL() string { return c.baseURL }

func normalizeBase(baseURL string) string {
	b := strings.TrimSpace(baseURL)
	if b == "" {
		b = DefaultBaseURL
	}
	return strings.TrimRight(b, "/")
}

// target names the host and credential one call should use. A zero value means
// "this client's serverless endpoint"; agent calls override both.
type target struct {
	baseURL  string
	apiKey   string
	keyLabel string
}

func (c *Client) resolve(t target) (string, string, error) {
	base := t.baseURL
	if base == "" {
		base = c.baseURL
	}
	key := strings.TrimSpace(t.apiKey)
	if key == "" {
		key = c.token
	}
	if key == "" {
		label := t.keyLabel
		if label == "" {
			label = "inference model_access_key"
		}
		return "", "", fmt.Errorf("%s not configured", label)
	}
	return base, key, nil
}

func (c *Client) post(ctx context.Context, t target, path string, in, out any) error {
	resp, err := c.rawPost(ctx, t, path, in)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return decodeBody(resp, out)
}

func (c *Client) rawPost(ctx context.Context, t target, path string, in any) (*http.Response, error) {
	base, key, err := c.resolve(t)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(in)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		return nil, failure(resp)
	}
	return resp, nil
}

func (c *Client) get(ctx context.Context, t target, path string, out any) error {
	base, key, err := c.resolve(t)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return failure(resp)
	}
	return decodeBody(resp, out)
}

func decodeBody(resp *http.Response, out any) error {
	if out == nil {
		_, err := io.Copy(io.Discard, resp.Body)
		return err
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

// failure turns an error response into the message the API put in it, falling
// back to the status line.
func failure(resp *http.Response) error {
	data, _ := io.ReadAll(resp.Body)
	var envelope struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if json.Unmarshal(data, &envelope) == nil {
		if len(envelope.Error) > 0 {
			var obj struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(envelope.Error, &obj) == nil && obj.Message != "" {
				return fmt.Errorf("%s", obj.Message)
			}
			var s string
			if json.Unmarshal(envelope.Error, &s) == nil && s != "" {
				return fmt.Errorf("%s", s)
			}
		}
		if envelope.Message != "" {
			return fmt.Errorf("%s", envelope.Message)
		}
	}
	if body := strings.TrimSpace(string(data)); body != "" {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, body)
	}
	return fmt.Errorf("HTTP %d", resp.StatusCode)
}

// ---- optional-value helpers ---------------------------------------------

// Form fields arrive as strings, so "" means "not set" and "0" means zero.
// These mirror the num()/str()/bool() helpers on the JavaScript side: an
// untouched field must never be sent, because the API treats a present null
// differently from an absent key.

func Float(v float64) *float64 { return &v }
func Int(v int) *int           { return &v }
func Bool(v bool) *bool        { return &v }

// ParseFloat returns nil for an empty or unparseable field.
func ParseFloat(s string) *float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var f float64
	if _, err := fmt.Sscanf(s, "%g", &f); err != nil {
		return nil
	}
	return &f
}

// ParseInt returns nil for an empty or unparseable field.
func ParseInt(s string) *int {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var i int
	if _, err := fmt.Sscanf(s, "%d", &i); err != nil {
		return nil
	}
	return &i
}

// SplitCSV turns "a, b ,c" into ["a","b","c"], returning nil when empty so the
// field is omitted rather than sent as [].
func SplitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// body drops unset values the same way the JS compactBody does.
type body map[string]any

func (b body) set(key string, value any) body {
	if value == nil {
		return b
	}
	switch v := value.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return b
		}
	case *float64:
		if v == nil {
			return b
		}
		b[key] = *v
		return b
	case *int:
		if v == nil {
			return b
		}
		b[key] = *v
		return b
	case *bool:
		if v == nil {
			return b
		}
		b[key] = *v
		return b
	case []string:
		if len(v) == 0 {
			return b
		}
	case []any:
		if len(v) == 0 {
			return b
		}
	case map[string]any:
		if len(v) == 0 {
			return b
		}
	}
	b[key] = value
	return b
}

// merge copies src over dst, used to layer stream flags onto a shared body.
func merge(dst body, src body) body {
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
