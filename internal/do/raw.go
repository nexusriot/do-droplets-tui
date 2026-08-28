package do

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/digitalocean/godo"
)

// The Gradient AI control plane lives on the same host, under the same bearer
// token, as everything else in this package — but godo has no bindings for it.
// Rather than stand up a second authenticated transport, internal/gradient
// borrows this one through the Transport interface below. That mirrors the
// Electron app, where GradientClient is constructed from a DOClient.

// Request performs an arbitrary DigitalOcean v2 API call. `path` is relative to
// the API root and starts with a slash ("/gen-ai/agents"); a full URL is also
// accepted so a pagination link can be followed verbatim. `out` may be nil for
// responses whose body is not needed (or is 204 No Content).
func (c *Client) Request(ctx context.Context, method, path string, body, out any) error {
	req, err := c.godo.NewRequest(ctx, method, apiPath(path), body)
	if err != nil {
		return err
	}
	_, err = c.godo.Do(ctx, req, out)
	return err
}

// ListAll walks every page of a paginated collection and returns the raw JSON
// elements of the top-level array named by `key`. Callers unmarshal each
// element themselves, which keeps this transport free of resource types.
func (c *Client) ListAll(ctx context.Context, path, key string) ([]json.RawMessage, error) {
	next := apiPath(path)
	if !strings.Contains(next, "per_page=") {
		sep := "?"
		if strings.Contains(next, "?") {
			sep = "&"
		}
		next += sep + "per_page=200"
	}

	var out []json.RawMessage
	for next != "" {
		var page struct {
			Links *godo.Links `json:"links"`
		}
		var envelope map[string]json.RawMessage

		req, err := c.godo.NewRequest(ctx, http.MethodGet, next, nil)
		if err != nil {
			return nil, err
		}
		if _, err := c.godo.Do(ctx, req, &envelope); err != nil {
			return nil, err
		}
		if raw, ok := envelope[key]; ok && len(raw) > 0 {
			var items []json.RawMessage
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, fmt.Errorf("decoding %q: %w", key, err)
			}
			out = append(out, items...)
		}
		if raw, ok := envelope["links"]; ok && len(raw) > 0 {
			if err := json.Unmarshal(raw, &page.Links); err != nil {
				page.Links = nil
			}
		}
		next = ""
		if page.Links != nil && page.Links.Pages != nil {
			next = page.Links.Pages.Next
		}
	}
	return out, nil
}

// RateLimit reports the rate-limit budget the most recent API call observed.
func (c *Client) RateLimit() RateLimitInfo {
	r := c.godo.GetRate()
	info := RateLimitInfo{Limit: r.Limit, Remaining: r.Remaining}
	if !r.Reset.Time.IsZero() {
		info.Reset = r.Reset.Time.UTC().Format("2006-01-02 15:04:05 MST")
	}
	return info
}

type RateLimitInfo struct {
	Limit     int
	Remaining int
	Reset     string
}

// apiPath normalises a caller-supplied path to something godo's NewRequest can
// resolve against its base URL.
func apiPath(path string) string {
	p := strings.TrimSpace(path)
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") {
		return p
	}
	if strings.HasPrefix(p, "/v2/") || p == "/v2" {
		return strings.TrimPrefix(p, "/")
	}
	return "v2/" + strings.TrimPrefix(p, "/")
}
