// Package gradient talks to the DigitalOcean Gradient AI Agentic Cloud
// control plane.
//
// Three related surfaces live on api.digitalocean.com alongside the classic
// resources, so they reuse the authenticated transport in internal/do rather
// than standing up a second one:
//
//	/v2/gen-ai/…               the Gradient AI platform (agents, knowledge
//	                           bases, models, evaluations, workspaces, …)
//	/v2/dedicated-inferences/… dedicated GPU inference deployments
//	/v2/vector-databases/…     managed vector databases
//
// The inference data planes (serverless, per-agent, batch) are NOT here: they
// use different hosts and their own keys. See internal/inference.
package gradient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const genAI = "/gen-ai"

// Transport is the authenticated DigitalOcean API transport this client
// borrows. *do.Client implements it.
type Transport interface {
	Request(ctx context.Context, method, path string, body, out any) error
	ListAll(ctx context.Context, path, key string) ([]json.RawMessage, error)
}

type Client struct {
	t Transport
}

func New(t Transport) *Client { return &Client{t: t} }

func (c *Client) get(ctx context.Context, path string, out any) error {
	return c.t.Request(ctx, "GET", path, nil, out)
}

func (c *Client) post(ctx context.Context, path string, body, out any) error {
	return c.t.Request(ctx, "POST", path, body, out)
}

func (c *Client) put(ctx context.Context, path string, body, out any) error {
	return c.t.Request(ctx, "PUT", path, body, out)
}

func (c *Client) patch(ctx context.Context, path string, body, out any) error {
	return c.t.Request(ctx, "PATCH", path, body, out)
}

func (c *Client) del(ctx context.Context, path string) error {
	return c.t.Request(ctx, "DELETE", path, nil, nil)
}

// listRows walks a paginated collection and decodes each element with `mapper`.
func listRows[T any](ctx context.Context, c *Client, path, key string, mapper func(json.RawMessage) (T, error)) ([]T, error) {
	raw, err := c.t.ListAll(ctx, path, key)
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(raw))
	for _, item := range raw {
		row, err := mapper(item)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

// decodeInto unmarshals one raw element into T.
func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	err := json.Unmarshal(raw, &v)
	return v, err
}

// ---- helpers -------------------------------------------------------------

// enc escapes one path segment.
func enc(v string) string { return url.PathEscape(strings.TrimSpace(v)) }

func trim(v string) string { return strings.TrimSpace(v) }

// body is a request body under construction. Empty strings, nil values and
// empty slices are dropped so a partial form never sends "" for a field the
// API validates as a UUID.
type body map[string]any

func (b body) setStr(key, value string) body {
	if v := strings.TrimSpace(value); v != "" {
		b[key] = v
	}
	return b
}

func (b body) setStrs(key string, values []string) body {
	if len(values) > 0 {
		b[key] = values
	}
	return b
}

func (b body) setInt(key string, value int) body {
	if value > 0 {
		b[key] = value
	}
	return b
}

func (b body) setBool(key string, value *bool) body {
	if value != nil {
		b[key] = *value
	}
	return b
}

func (b body) setAny(key string, value any) body {
	if value != nil {
		b[key] = value
	}
	return b
}

// Bool is a convenience for the optional tri-state booleans the API
// distinguishes from "not sent".
func Bool(v bool) *bool { return &v }

func errRequired(what string) error { return fmt.Errorf("%s is required", what) }

// providerSeg maps a provider name to its URL segment. Both providers expose
// an identical key-management shape, so one pair of helpers with the provider
// as a parameter covers all twelve endpoints.
func providerSeg(provider string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "anthropic":
		return "anthropic", nil
	case "openai", "open_ai":
		return "openai", nil
	default:
		return "", fmt.Errorf("unknown model provider: %s", provider)
	}
}

// Providers is the set providerSeg accepts, for menus.
var Providers = []string{"anthropic", "openai"}

func queryString(pairs ...[2]string) string {
	q := url.Values{}
	for _, p := range pairs {
		if p[1] != "" {
			q.Set(p[0], p[1])
		}
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}
