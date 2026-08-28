package do

import (
	"context"
	"strconv"
	"strings"

	"github.com/digitalocean/godo"
)

type TagRow struct {
	Name      string
	Total     int
	Droplets  int
	Volumes   int
	Images    int
	Snapshots int
	Databases int
}

// TagResource is one membership entry. IDs are strings even for droplets,
// which is what the API expects.
type TagResource struct {
	ID   string
	Type string // droplet | image | volume | volume_snapshot | database | load_balancer
}

func (c *Client) ListTags(ctx context.Context) ([]TagRow, error) {
	var out []TagRow
	err := eachPage(func(opt *godo.ListOptions) (*godo.Response, error) {
		tags, resp, err := c.godo.Tags.List(ctx, opt)
		if err != nil {
			return resp, err
		}
		for _, t := range tags {
			out = append(out, tagToRow(t))
		}
		return resp, nil
	})
	return out, err
}

func (c *Client) CreateTag(ctx context.Context, name string) (*godo.Tag, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errEmpty("tag name")
	}
	t, _, err := c.godo.Tags.Create(ctx, &godo.TagCreateRequest{Name: name})
	return t, err
}

// DeleteTag removes a tag. Tag names are case-stable: the canonical
// capitalisation from the list is what the API matches on.
func (c *Client) DeleteTag(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errEmpty("tag name")
	}
	_, err := c.godo.Tags.Delete(ctx, name)
	return err
}

func (c *Client) TagResources(ctx context.Context, name string, resources []TagResource) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errEmpty("tag name")
	}
	_, err := c.godo.Tags.TagResources(ctx, name, &godo.TagResourcesRequest{Resources: toGodoResources(resources)})
	return err
}

func (c *Client) UntagResources(ctx context.Context, name string, resources []TagResource) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errEmpty("tag name")
	}
	_, err := c.godo.Tags.UntagResources(ctx, name, &godo.UntagResourcesRequest{Resources: toGodoResources(resources)})
	return err
}

// TagDroplets is the common case: put a set of droplet IDs behind one tag.
func (c *Client) TagDroplets(ctx context.Context, name string, dropletIDs []int) error {
	return c.TagResources(ctx, name, dropletResources(dropletIDs))
}

func (c *Client) UntagDroplets(ctx context.Context, name string, dropletIDs []int) error {
	return c.UntagResources(ctx, name, dropletResources(dropletIDs))
}

func dropletResources(ids []int) []TagResource {
	out := make([]TagResource, 0, len(ids))
	for _, id := range ids {
		out = append(out, TagResource{ID: strconv.Itoa(id), Type: "droplet"})
	}
	return out
}

func toGodoResources(resources []TagResource) []godo.Resource {
	out := make([]godo.Resource, 0, len(resources))
	for _, r := range resources {
		out = append(out, godo.Resource{ID: r.ID, Type: godo.ResourceType(r.Type)})
	}
	return out
}

func tagToRow(t godo.Tag) TagRow {
	row := TagRow{Name: t.Name}
	res := t.Resources
	if res == nil {
		return row
	}
	row.Total = res.Count
	if res.Droplets != nil {
		row.Droplets = res.Droplets.Count
	}
	if res.Volumes != nil {
		row.Volumes = res.Volumes.Count
	}
	if res.Images != nil {
		row.Images = res.Images.Count
	}
	if res.VolumeSnapshots != nil {
		row.Snapshots = res.VolumeSnapshots.Count
	}
	if res.Databases != nil {
		row.Databases = res.Databases.Count
	}
	return row
}
