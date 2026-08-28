package do

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

// Spaces access keys are managed through the control plane (/v2/spaces/keys)
// even though the buckets they unlock are S3-compatible and live elsewhere.
// godo has no bindings for this surface, so it goes over the raw transport.

type SpacesKeyRow struct {
	Name      string
	AccessKey string
	SecretKey string // only ever returned at creation
	Grants    string
	Created   string
}

// SpacesKeyGrant scopes a key to one bucket. An empty bucket with permission
// "fullaccess" is the account-wide key the console calls "all buckets".
type SpacesKeyGrant struct {
	Bucket     string `json:"bucket"`
	Permission string `json:"permission"` // read | readwrite | fullaccess
}

type spacesKeyJSON struct {
	Name      string           `json:"name"`
	AccessKey string           `json:"access_key"`
	SecretKey string           `json:"secret_key"`
	Grants    []SpacesKeyGrant `json:"grants"`
	CreatedAt string           `json:"created_at"`
}

func (c *Client) ListSpacesKeys(ctx context.Context) ([]SpacesKeyRow, error) {
	raw, err := c.ListAll(ctx, "/spaces/keys", "keys")
	if err != nil {
		return nil, err
	}
	out := make([]SpacesKeyRow, 0, len(raw))
	for _, item := range raw {
		var k spacesKeyJSON
		if err := json.Unmarshal(item, &k); err != nil {
			return nil, err
		}
		out = append(out, spacesKeyToRow(k))
	}
	return out, nil
}

// CreateSpacesKey returns the row including its secret — the API reveals the
// secret exactly once, here, and never again.
func (c *Client) CreateSpacesKey(ctx context.Context, name string, grants []SpacesKeyGrant) (*SpacesKeyRow, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errEmpty("key name")
	}
	body := map[string]any{"name": name}
	if len(grants) > 0 {
		body["grants"] = grants
	}
	var out struct {
		Key spacesKeyJSON `json:"key"`
	}
	if err := c.Request(ctx, http.MethodPost, "/spaces/keys", body, &out); err != nil {
		return nil, err
	}
	row := spacesKeyToRow(out.Key)
	return &row, nil
}

func (c *Client) DeleteSpacesKey(ctx context.Context, accessKey string) error {
	accessKey = strings.TrimSpace(accessKey)
	if accessKey == "" {
		return errEmpty("access key")
	}
	return c.Request(ctx, http.MethodDelete, "/spaces/keys/"+url.PathEscape(accessKey), nil, nil)
}

func spacesKeyToRow(k spacesKeyJSON) SpacesKeyRow {
	row := SpacesKeyRow{
		Name:      k.Name,
		AccessKey: k.AccessKey,
		SecretKey: k.SecretKey,
		Created:   k.CreatedAt,
	}
	parts := make([]string, 0, len(k.Grants))
	for _, g := range k.Grants {
		bucket := g.Bucket
		if bucket == "" {
			bucket = "*"
		}
		parts = append(parts, bucket+":"+g.Permission)
	}
	row.Grants = strings.Join(parts, ",")
	return row
}

// ParseSpacesGrants parses "bucket:readwrite,other:read" into grants. A bare
// permission with no bucket ("fullaccess") grants across every bucket.
func ParseSpacesGrants(csv string) []SpacesKeyGrant {
	var out []SpacesKeyGrant
	for _, part := range strings.Split(csv, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		bucket, perm, ok := strings.Cut(part, ":")
		if !ok {
			out = append(out, SpacesKeyGrant{Permission: strings.TrimSpace(bucket)})
			continue
		}
		out = append(out, SpacesKeyGrant{
			Bucket:     strings.TrimSpace(bucket),
			Permission: strings.TrimSpace(perm),
		})
	}
	return out
}
