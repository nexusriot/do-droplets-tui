package do

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/digitalocean/godo"
)

type DatabaseRow struct {
	ID       string
	Name     string
	Engine   string
	Version  string
	Status   string
	Region   string
	Size     string
	NumNodes int
	Host     string
	Port     string
	User     string
	DBNames  string
	Tags     string
	Created  string
}

type DatabaseFirewallRuleRow struct {
	UUID    string
	Type    string // ip_addr | droplet | k8s | tag | app
	Value   string
	Created string
}

type CreateDatabaseReq struct {
	Name     string
	Engine   string
	Version  string
	Size     string
	Region   string
	NumNodes int
	VPCUUID  string
	Tags     []string
}

func (c *Client) ListDatabases(ctx context.Context) ([]DatabaseRow, error) {
	var out []DatabaseRow
	err := eachPage(func(opt *godo.ListOptions) (*godo.Response, error) {
		dbs, resp, err := c.godo.Databases.List(ctx, opt)
		if err != nil {
			return resp, err
		}
		for _, d := range dbs {
			out = append(out, databaseToRow(d))
		}
		return resp, nil
	})
	return out, err
}

func (c *Client) GetDatabase(ctx context.Context, uuid string) (*godo.Database, error) {
	uuid = strings.TrimSpace(uuid)
	if uuid == "" {
		return nil, errEmpty("database id")
	}
	db, _, err := c.godo.Databases.Get(ctx, uuid)
	return db, err
}

func (c *Client) CreateDatabase(ctx context.Context, r CreateDatabaseReq) (*godo.Database, error) {
	name := strings.TrimSpace(r.Name)
	if name == "" {
		return nil, errEmpty("cluster name")
	}
	req := &godo.DatabaseCreateRequest{
		Name:       name,
		EngineSlug: defaultStr(r.Engine, "pg"),
		SizeSlug:   defaultStr(r.Size, "db-s-1vcpu-1gb"),
		Region:     defaultStr(r.Region, "fra1"),
		NumNodes:   max(1, r.NumNodes),
	}
	if v := strings.TrimSpace(r.Version); v != "" {
		req.Version = v
	}
	if v := strings.TrimSpace(r.VPCUUID); v != "" {
		req.PrivateNetworkUUID = v
	}
	if len(r.Tags) > 0 {
		req.Tags = r.Tags
	}
	db, _, err := c.godo.Databases.Create(ctx, req)
	return db, err
}

func (c *Client) DeleteDatabase(ctx context.Context, uuid string) error {
	uuid = strings.TrimSpace(uuid)
	if uuid == "" {
		return errEmpty("database id")
	}
	_, err := c.godo.Databases.Delete(ctx, uuid)
	return err
}

func (c *Client) ResizeDatabase(ctx context.Context, uuid, size string, numNodes int) error {
	uuid = strings.TrimSpace(uuid)
	size = strings.TrimSpace(size)
	if uuid == "" {
		return errEmpty("database id")
	}
	if size == "" {
		return errEmpty("size")
	}
	_, err := c.godo.Databases.Resize(ctx, uuid, &godo.DatabaseResizeRequest{
		SizeSlug: size,
		NumNodes: max(1, numNodes),
	})
	return err
}

func (c *Client) GetDatabaseFirewall(ctx context.Context, uuid string) ([]DatabaseFirewallRuleRow, error) {
	uuid = strings.TrimSpace(uuid)
	if uuid == "" {
		return nil, errEmpty("database id")
	}
	rules, _, err := c.godo.Databases.GetFirewallRules(ctx, uuid)
	if err != nil {
		return nil, err
	}
	out := make([]DatabaseFirewallRuleRow, 0, len(rules))
	for _, r := range rules {
		row := DatabaseFirewallRuleRow{UUID: r.UUID, Type: r.Type, Value: r.Value}
		if !r.CreatedAt.IsZero() {
			row.Created = r.CreatedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, row)
	}
	return out, nil
}

// SetDatabaseFirewall replaces the whole trusted-source set — the API has no
// add/remove, so the caller sends the list it wants to end up with.
func (c *Client) SetDatabaseFirewall(ctx context.Context, uuid string, rules []DatabaseFirewallRuleRow) error {
	uuid = strings.TrimSpace(uuid)
	if uuid == "" {
		return errEmpty("database id")
	}
	req := &godo.DatabaseUpdateFirewallRulesRequest{Rules: make([]*godo.DatabaseFirewallRule, 0, len(rules))}
	for _, r := range rules {
		req.Rules = append(req.Rules, &godo.DatabaseFirewallRule{
			Type:  strings.TrimSpace(r.Type),
			Value: strings.TrimSpace(r.Value),
		})
	}
	_, err := c.godo.Databases.UpdateFirewallRules(ctx, uuid, req)
	return err
}

// ParseDatabaseFirewallCSV parses "ip_addr:1.2.3.4,tag:web,droplet:123" into
// trusted-source rules. A bare value with no "kind:" prefix is an ip_addr.
func ParseDatabaseFirewallCSV(csv string) []DatabaseFirewallRuleRow {
	var out []DatabaseFirewallRuleRow
	for _, part := range strings.Split(csv, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kind, value, ok := strings.Cut(part, ":")
		if !ok {
			out = append(out, DatabaseFirewallRuleRow{Type: "ip_addr", Value: part})
			continue
		}
		out = append(out, DatabaseFirewallRuleRow{
			Type:  strings.ToLower(strings.TrimSpace(kind)),
			Value: strings.TrimSpace(value),
		})
	}
	return out
}

func databaseToRow(d godo.Database) DatabaseRow {
	row := DatabaseRow{
		ID:       d.ID,
		Name:     d.Name,
		Engine:   d.EngineSlug,
		Version:  d.VersionSlug,
		Status:   d.Status,
		Region:   d.RegionSlug,
		Size:     d.SizeSlug,
		NumNodes: d.NumNodes,
		DBNames:  strings.Join(d.DBNames, ","),
		Tags:     strings.Join(d.Tags, ","),
	}
	if d.Connection != nil {
		row.Host = d.Connection.Host
		row.User = d.Connection.User
		if d.Connection.Port > 0 {
			row.Port = strconv.Itoa(d.Connection.Port)
		}
	}
	if !d.CreatedAt.IsZero() {
		row.Created = d.CreatedAt.UTC().Format(time.RFC3339)
	}
	return row
}

func defaultStr(v, fallback string) string {
	if s := strings.TrimSpace(v); s != "" {
		return s
	}
	return fallback
}
