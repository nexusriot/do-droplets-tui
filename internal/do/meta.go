package do

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/digitalocean/godo"
)

type RegionRow struct {
	Slug      string
	Name      string
	Available bool
	SizeCount int
	Features  string
}

type SizeRow struct {
	Slug         string
	Description  string
	Available    bool
	MemoryMB     int
	VCPUs        int
	DiskGB       int
	TransferTB   float64
	PriceMonthly float64
	PriceHourly  float64
	RegionCount  int
	Regions      string
	GPU          string
}

func (c *Client) ListRegions(ctx context.Context) ([]RegionRow, error) {
	var out []RegionRow
	err := eachPage(func(opt *godo.ListOptions) (*godo.Response, error) {
		regions, resp, err := c.godo.Regions.List(ctx, opt)
		if err != nil {
			return resp, err
		}
		for _, r := range regions {
			out = append(out, RegionRow{
				Slug:      r.Slug,
				Name:      r.Name,
				Available: r.Available,
				SizeCount: len(r.Sizes),
				Features:  strings.Join(r.Features, ","),
			})
		}
		return resp, nil
	})
	return out, err
}

func (c *Client) ListSizes(ctx context.Context) ([]SizeRow, error) {
	var out []SizeRow
	err := eachPage(func(opt *godo.ListOptions) (*godo.Response, error) {
		sizes, resp, err := c.godo.Sizes.List(ctx, opt)
		if err != nil {
			return resp, err
		}
		for _, s := range sizes {
			row := SizeRow{
				Slug:         s.Slug,
				Description:  s.Description,
				Available:    s.Available,
				MemoryMB:     s.Memory,
				VCPUs:        s.Vcpus,
				DiskGB:       s.Disk,
				TransferTB:   s.Transfer,
				PriceMonthly: s.PriceMonthly,
				PriceHourly:  s.PriceHourly,
				RegionCount:  len(s.Regions),
				Regions:      strings.Join(s.Regions, ","),
			}
			if s.GPUInfo != nil {
				row.GPU = fmt.Sprintf("%d x %s", s.GPUInfo.Count, s.GPUInfo.Model)
			}
			out = append(out, row)
		}
		return resp, nil
	})
	return out, err
}

type ActionRow struct {
	ID           int
	Status       string
	Type         string
	StartedAt    string
	CompletedAt  string
	Duration     string
	ResourceID   int
	ResourceType string
	Region       string
}

func (c *Client) ListActions(ctx context.Context) ([]ActionRow, error) {
	var out []ActionRow
	err := eachPage(func(opt *godo.ListOptions) (*godo.Response, error) {
		actions, resp, err := c.godo.Actions.List(ctx, opt)
		if err != nil {
			return resp, err
		}
		for _, a := range actions {
			out = append(out, actionToRow(a))
		}
		return resp, nil
	})
	return out, err
}

func (c *Client) GetAction(ctx context.Context, id int) (*ActionRow, error) {
	a, _, err := c.godo.Actions.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	row := actionToRow(*a)
	return &row, nil
}

func actionToRow(a godo.Action) ActionRow {
	row := ActionRow{
		ID:           a.ID,
		Status:       a.Status,
		Type:         a.Type,
		ResourceID:   a.ResourceID,
		ResourceType: a.ResourceType,
		Region:       a.RegionSlug,
	}
	if row.Region == "" && a.Region != nil {
		row.Region = a.Region.Slug
	}
	if a.StartedAt != nil {
		row.StartedAt = a.StartedAt.UTC().Format(time.RFC3339)
	}
	if a.CompletedAt != nil {
		row.CompletedAt = a.CompletedAt.UTC().Format(time.RFC3339)
	}
	if a.StartedAt != nil && a.CompletedAt != nil {
		row.Duration = a.CompletedAt.Sub(a.StartedAt.Time).Round(time.Second).String()
	}
	return row
}

func (c *Client) CreateSSHKey(ctx context.Context, name, publicKey string) (*godo.Key, error) {
	name = strings.TrimSpace(name)
	publicKey = strings.TrimSpace(publicKey)
	if name == "" {
		return nil, errEmpty("SSH key name")
	}
	if publicKey == "" {
		return nil, errEmpty("public key")
	}
	k, _, err := c.godo.Keys.Create(ctx, &godo.KeyCreateRequest{Name: name, PublicKey: publicKey})
	return k, err
}

func (c *Client) DeleteSSHKey(ctx context.Context, id int) error {
	_, err := c.godo.Keys.DeleteByID(ctx, id)
	return err
}
