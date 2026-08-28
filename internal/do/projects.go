package do

import (
	"context"
	"strings"

	"github.com/digitalocean/godo"
)

type ProjectRow struct {
	ID          string
	Name        string
	Description string
	Purpose     string
	Environment string
	IsDefault   bool
	Created     string
}

type ProjectResourceRow struct {
	URN        string
	Status     string
	SelfLink   string
	AssignedAt string
}

type CreateProjectReq struct {
	Name        string
	Description string
	Purpose     string
	Environment string
}

// UpdateProjectReq carries only the fields the form actually touched; empty
// strings are left alone so a partial edit never blanks a field.
type UpdateProjectReq struct {
	Name        string
	Description string
	Purpose     string
	Environment string
	SetDefault  bool
}

func (c *Client) ListProjects(ctx context.Context) ([]ProjectRow, error) {
	var out []ProjectRow
	err := eachPage(func(opt *godo.ListOptions) (*godo.Response, error) {
		projects, resp, err := c.godo.Projects.List(ctx, opt)
		if err != nil {
			return resp, err
		}
		for _, p := range projects {
			out = append(out, projectToRow(p))
		}
		return resp, nil
	})
	return out, err
}

func (c *Client) GetProject(ctx context.Context, id string) (*ProjectRow, error) {
	p, _, err := c.godo.Projects.Get(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	row := projectToRow(*p)
	return &row, nil
}

func (c *Client) CreateProject(ctx context.Context, r CreateProjectReq) (*godo.Project, error) {
	name := strings.TrimSpace(r.Name)
	if name == "" {
		return nil, errEmpty("project name")
	}
	p, _, err := c.godo.Projects.Create(ctx, &godo.CreateProjectRequest{
		Name:        name,
		Description: strings.TrimSpace(r.Description),
		Purpose:     strings.TrimSpace(r.Purpose),
		Environment: strings.TrimSpace(r.Environment),
	})
	return p, err
}

func (c *Client) UpdateProject(ctx context.Context, id string, r UpdateProjectReq) (*godo.Project, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errEmpty("project id")
	}
	req := &godo.UpdateProjectRequest{}
	if v := strings.TrimSpace(r.Name); v != "" {
		req.Name = v
	}
	if v := strings.TrimSpace(r.Description); v != "" {
		req.Description = v
	}
	if v := strings.TrimSpace(r.Purpose); v != "" {
		req.Purpose = v
	}
	if v := strings.TrimSpace(r.Environment); v != "" {
		req.Environment = v
	}
	if r.SetDefault {
		req.IsDefault = true
	}
	p, _, err := c.godo.Projects.Update(ctx, id, req)
	return p, err
}

func (c *Client) DeleteProject(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errEmpty("project id")
	}
	_, err := c.godo.Projects.Delete(ctx, id)
	return err
}

func (c *Client) ListProjectResources(ctx context.Context, id string) ([]ProjectResourceRow, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errEmpty("project id")
	}
	var out []ProjectResourceRow
	err := eachPage(func(opt *godo.ListOptions) (*godo.Response, error) {
		resources, resp, err := c.godo.Projects.ListResources(ctx, id, opt)
		if err != nil {
			return resp, err
		}
		for _, r := range resources {
			row := ProjectResourceRow{URN: r.URN, Status: r.Status, AssignedAt: r.AssignedAt}
			if r.Links != nil {
				row.SelfLink = r.Links.Self
			}
			out = append(out, row)
		}
		return resp, nil
	})
	return out, err
}

// AssignProjectResources moves resources into a project by URN
// ("do:droplet:1234", "do:volume:<uuid>", …).
func (c *Client) AssignProjectResources(ctx context.Context, id string, urns []string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errEmpty("project id")
	}
	if len(urns) == 0 {
		return errString("at least one resource URN is required")
	}
	anyURNs := make([]any, 0, len(urns))
	for _, u := range urns {
		if u = strings.TrimSpace(u); u != "" {
			anyURNs = append(anyURNs, u)
		}
	}
	if len(anyURNs) == 0 {
		return errString("at least one resource URN is required")
	}
	_, _, err := c.godo.Projects.AssignResources(ctx, id, anyURNs...)
	return err
}

func projectToRow(p godo.Project) ProjectRow {
	return ProjectRow{
		ID:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		Purpose:     p.Purpose,
		Environment: p.Environment,
		IsDefault:   p.IsDefault,
		Created:     p.CreatedAt,
	}
}
