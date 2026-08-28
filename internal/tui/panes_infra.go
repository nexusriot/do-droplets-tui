package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/digitalocean/godo"

	"github.com/nexusriot/do-droplets-tui/internal/do"
)

// Classic DigitalOcean resources that arrived after the original tabs: load
// balancers, certificates, tags, projects, managed databases, the account-wide
// action feed, region/size catalogues, SSH keys and Spaces access keys.

func init() {
	registerPanes(
		loadBalancerPane(), loadBalancerDetailPane(),
		certificatePane(),
		tagPane(),
		projectPane(), projectResourcePane(),
		databasePane(), databaseFirewallPane(),
		tagDropletsPane(),
		actionPane(),
		regionPane(), sizePane(),
		sshKeyPane(),
		spacesKeyPane(),
	)
}

// ---- load balancers ------------------------------------------------------

func loadBalancerPane() pane {
	return pane{
		ID:     "loadbalancers",
		Title:  "Load Balancers",
		Group:  "Infrastructure",
		Hotkey: "b",
		Columns: []table.Column{
			col("Name", 24), col("IP", 16), col("Status", 10),
			col("Region", 8), col("Droplets", 9), col("Rules", 6), col("Tag", 14),
		},
		Child: "loadbalancer",
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.api.ListLoadBalancers(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.IP, r.Status, r.Region,
					itoa(r.DropletCount), itoa(r.RuleCount), r.Tag))
				d.Items = append(d.Items, paneItem{ID: r.ID, Name: r.Name})
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key:  "c",
				Name: "Create",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "web-lb"},
					{Label: "Region", Placeholder: "fra1"},
					{Label: "Forwarding rules", Placeholder: "80:http->8080:http, 443:https->8080:http"},
					{Label: "Droplet IDs", Placeholder: "CSV; ignored when a tag is set"},
					{Label: "Tag", Placeholder: "membership by tag instead of ids"},
					{Label: "VPC UUID", Placeholder: "optional"},
					{Label: "Redirect HTTP->HTTPS", Placeholder: "y/n"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Create load balancer " + in.get("Name") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					rules, err := do.ParseForwardingRules(in.get("Forwarding rules"))
					if err != nil {
						return "", err
					}
					ids, err := do.ParseCSVInts(in.get("Droplet IDs"))
					if err != nil {
						return "", err
					}
					lb, err := c.api.CreateLoadBalancer(ctx, do.CreateLoadBalancerReq{
						Name:                in.get("Name"),
						Region:              in.get("Region"),
						ForwardingRules:     rules,
						DropletIDs:          ids,
						Tag:                 in.get("Tag"),
						VPCUUID:             in.get("VPC UUID"),
						RedirectHTTPToHTTPS: in.yes("Redirect HTTP->HTTPS"),
					})
					if err != nil {
						return "", err
					}
					return "Created load balancer " + lb.Name, nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete load balancer " + sel.Name + "?\nThis cannot be undone."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.api.DeleteLoadBalancer(ctx, sel.ID)
				},
			},
			{
				Key: "a", Name: "Add droplets", NeedsSel: true,
				Form: []fieldSpec{{Label: "Droplet IDs", Placeholder: "1234,5678"}},
				Confirm: func(sel paneItem, in formValues) string {
					return "Add droplets " + in.get("Droplet IDs") + " to " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					ids, err := do.ParseCSVInts(in.get("Droplet IDs"))
					if err != nil {
						return "", err
					}
					return "Added droplets", c.api.AddLoadBalancerDroplets(ctx, sel.ID, ids...)
				},
			},
			{
				Key: "x", Name: "Remove droplets", NeedsSel: true,
				Form: []fieldSpec{{Label: "Droplet IDs", Placeholder: "1234,5678"}},
				Confirm: func(sel paneItem, in formValues) string {
					return "Remove droplets " + in.get("Droplet IDs") + " from " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					ids, err := do.ParseCSVInts(in.get("Droplet IDs"))
					if err != nil {
						return "", err
					}
					return "Removed droplets", c.api.RemoveLoadBalancerDroplets(ctx, sel.ID, ids...)
				},
			},
		},
	}
}

// loadBalancerDetailPane lists one load balancer's forwarding rules, which is
// also where rules are added and removed.
func loadBalancerDetailPane() pane {
	return pane{
		ID:      "loadbalancer",
		Title:   "Forwarding rules",
		Columns: []table.Column{col("Rule", 60), col("Certificate", 26)},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			d, err := c.api.GetLoadBalancer(ctx, parent.ID)
			if err != nil {
				return paneData{}, err
			}
			var out paneData
			for i, r := range d.RawRules {
				out.Rows = append(out.Rows, row(do.DescribeForwardingRule(r), r.CertificateID))
				out.Items = append(out.Items, paneItem{
					ID:   itoa(i),
					Name: do.DescribeForwardingRule(r),
					Fields: map[string]string{
						"lb":              parent.ID,
						"entry_protocol":  r.EntryProtocol,
						"entry_port":      itoa(r.EntryPort),
						"target_protocol": r.TargetProtocol,
						"target_port":     itoa(r.TargetPort),
						"certificate_id":  r.CertificateID,
						"tls_passthrough": yesNo(r.TlsPassthrough),
					},
				})
			}
			out.Note = fmt.Sprintf("%s — %s | status %s | droplets %v | tag %q | vpc %s\nhealth: %s\nsticky: %s\nredirect-https=%s proxy-protocol=%s backend-keepalive=%s",
				d.Row.Name, d.Row.IP, d.Row.Status, d.Droplets, d.Tag, d.VPCUUID,
				orDash(d.HealthCheck), orDash(d.StickySessions),
				yesNo(d.RedirectHTTPToHTTPS), yesNo(d.ProxyProtocol), yesNo(d.BackendKeepalive))
			return out, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Add rule",
				Form: []fieldSpec{{Label: "Rule", Placeholder: "443:https->8080:http"}},
				Confirm: func(_ paneItem, in formValues) string {
					return "Add forwarding rule " + in.get("Rule") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					rules, err := do.ParseForwardingRules(in.get("Rule"))
					if err != nil {
						return "", err
					}
					return "Rule added", c.api.AddLoadBalancerForwardingRules(ctx, sel.field("lb"), rules...)
				},
			},
			{
				Key: "d", Name: "Delete rule", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete forwarding rule " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					rule := godoForwardingRule(sel)
					return "Rule deleted", c.api.RemoveLoadBalancerForwardingRules(ctx, sel.field("lb"), rule)
				},
			},
		},
	}
}

// ---- certificates --------------------------------------------------------

func certificatePane() pane {
	return pane{
		ID:     "certificates",
		Title:  "Certificates",
		Group:  "Infrastructure",
		Hotkey: "c",
		Columns: []table.Column{
			col("Name", 24), col("Type", 13), col("State", 10),
			col("DNS names", 32), col("Expires", 22),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.api.ListCertificates(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.Type, r.State, r.DNSNames, r.NotAfter))
				d.Items = append(d.Items, paneItem{
					ID:   r.ID,
					Name: r.Name,
					Detail: fmt.Sprintf("ID: %s\nType: %s\nState: %s\nDNS names: %s\nSHA-1: %s\nNot after: %s\nCreated: %s",
						r.ID, r.Type, r.State, r.DNSNames, r.SHA1, r.NotAfter, r.Created),
				})
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "example-com"},
					{Label: "Type", Placeholder: "lets_encrypt | custom"},
					{Label: "DNS names", Placeholder: "example.com,www.example.com (lets_encrypt)"},
					{Label: "Leaf certificate", Placeholder: "PEM (custom)"},
					{Label: "Private key", Placeholder: "PEM (custom)"},
					{Label: "Certificate chain", Placeholder: "PEM (custom, optional)"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Create certificate " + in.get("Name") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					cert, err := c.api.CreateCertificate(ctx, do.CreateCertificateReq{
						Name:             in.get("Name"),
						Type:             in.get("Type"),
						DNSNames:         in.list("DNS names"),
						LeafCertificate:  in.raw("Leaf certificate"),
						PrivateKey:       in.raw("Private key"),
						CertificateChain: in.raw("Certificate chain"),
					})
					if err != nil {
						return "", err
					}
					return "Created certificate " + cert.Name, nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete certificate " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.api.DeleteCertificate(ctx, sel.ID)
				},
			},
		},
	}
}

// ---- tags ----------------------------------------------------------------

func tagPane() pane {
	return pane{
		ID:     "tags",
		Title:  "Tags",
		Group:  "Infrastructure",
		Hotkey: "t",
		Columns: []table.Column{
			col("Name", 28), col("Total", 7), col("Droplets", 9),
			col("Volumes", 8), col("Images", 7), col("Snapshots", 10), col("Databases", 10),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.api.ListTags(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, itoa(r.Total), itoa(r.Droplets),
					itoa(r.Volumes), itoa(r.Images), itoa(r.Snapshots), itoa(r.Databases)))
				d.Items = append(d.Items, paneItem{ID: r.Name, Name: r.Name})
			}
			return d, nil
		},
		Child: "tagdroplets",
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form:    []fieldSpec{{Label: "Name", Placeholder: "production"}},
				Confirm: func(_ paneItem, in formValues) string { return "Create tag " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					t, err := c.api.CreateTag(ctx, in.get("Name"))
					if err != nil {
						return "", err
					}
					return "Created tag " + t.Name, nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete tag " + sel.Name + "?\nIt is removed from every resource carrying it."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted tag " + sel.Name, c.api.DeleteTag(ctx, sel.ID)
				},
			},
			{
				Key: "a", Name: "Tag droplets", NeedsSel: true,
				Form: []fieldSpec{{Label: "Droplet IDs", Placeholder: "1234,5678"}},
				Confirm: func(sel paneItem, in formValues) string {
					return "Tag droplets " + in.get("Droplet IDs") + " with " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					ids, err := do.ParseCSVInts(in.get("Droplet IDs"))
					if err != nil {
						return "", err
					}
					return "Tagged", c.api.TagDroplets(ctx, sel.ID, ids)
				},
			},
			{
				Key: "x", Name: "Untag droplets", NeedsSel: true,
				Form: []fieldSpec{{Label: "Droplet IDs", Placeholder: "1234,5678"}},
				Confirm: func(sel paneItem, in formValues) string {
					return "Remove " + sel.Name + " from droplets " + in.get("Droplet IDs") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					ids, err := do.ParseCSVInts(in.get("Droplet IDs"))
					if err != nil {
						return "", err
					}
					return "Untagged", c.api.UntagDroplets(ctx, sel.ID, ids)
				},
			},
			{
				Key: "R", Name: "Tag resource", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Resource type", Placeholder: "droplet | volume | image | volume_snapshot | database"},
					{Label: "Resource IDs", Placeholder: "CSV of ids"},
				},
				Confirm: func(sel paneItem, in formValues) string {
					return fmt.Sprintf("Tag %s %s with %s?", in.get("Resource type"), in.get("Resource IDs"), sel.Name)
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					return "Tagged", c.api.TagResources(ctx, sel.ID, tagResources(in))
				},
			},
			{
				Key: "U", Name: "Untag resource", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Resource type", Placeholder: "droplet | volume | image | volume_snapshot | database"},
					{Label: "Resource IDs", Placeholder: "CSV of ids"},
				},
				Confirm: func(sel paneItem, in formValues) string {
					return fmt.Sprintf("Remove %s from %s %s?", sel.Name, in.get("Resource type"), in.get("Resource IDs"))
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					return "Untagged", c.api.UntagResources(ctx, sel.ID, tagResources(in))
				},
			},
		},
	}
}

func tagResources(in formValues) []do.TagResource {
	kind := in.get("Resource type")
	var out []do.TagResource
	for _, id := range in.list("Resource IDs") {
		out = append(out, do.TagResource{ID: id, Type: kind})
	}
	return out
}

// tagDropletsPane shows which droplets currently carry the selected tag.
func tagDropletsPane() pane {
	return pane{
		ID:      "tagdroplets",
		Title:   "Tagged droplets",
		Columns: []table.Column{col("ID", 10), col("Name", 28), col("Region", 8), col("Size", 16), col("Status", 10), col("IPv4", 16)},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.api.ListDropletsByTag(ctx, parent.ID)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(itoa(r.ID), r.Name, r.Region, r.Size, r.Status, r.IPv4))
				d.Items = append(d.Items, paneItem{ID: itoa(r.ID), Name: r.Name})
			}
			d.Note = "droplets carrying " + parent.Name
			return d, nil
		},
	}
}

// ---- projects ------------------------------------------------------------

func projectPane() pane {
	return pane{
		ID:     "projects",
		Title:  "Projects",
		Group:  "Account",
		Hotkey: "p",
		Columns: []table.Column{
			col("Name", 24), col("Purpose", 22), col("Environment", 12),
			col("Default", 8), col("Description", 30),
		},
		Child: "projectresources",
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.api.ListProjects(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.Purpose, r.Environment, yesNo(r.IsDefault), r.Description))
				d.Items = append(d.Items, paneItem{ID: r.ID, Name: r.Name,
					Fields: map[string]string{
						"purpose":     r.Purpose,
						"environment": r.Environment,
						"description": r.Description,
					}})
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "my-project"},
					{Label: "Description", Placeholder: "optional"},
					{Label: "Purpose", Placeholder: "Web Application"},
					{Label: "Environment", Placeholder: "Development | Staging | Production"},
				},
				Confirm: func(_ paneItem, in formValues) string { return "Create project " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					p, err := c.api.CreateProject(ctx, do.CreateProjectReq{
						Name:        in.get("Name"),
						Description: in.get("Description"),
						Purpose:     in.get("Purpose"),
						Environment: in.get("Environment"),
					})
					if err != nil {
						return "", err
					}
					return "Created project " + p.Name, nil
				},
			},
			{
				Key: "e", Name: "Edit", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Name", Default: func(sel paneItem) string { return sel.Name }},
					{Label: "Description", Default: func(sel paneItem) string { return sel.field("description") }},
					{Label: "Purpose", Default: func(sel paneItem) string { return sel.field("purpose") }},
					{Label: "Environment", Default: func(sel paneItem) string { return sel.field("environment") }},
					{Label: "Make default", Placeholder: "y/n"},
				},
				Confirm: func(sel paneItem, _ formValues) string { return "Update project " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					p, err := c.api.UpdateProject(ctx, sel.ID, do.UpdateProjectReq{
						Name:        in.get("Name"),
						Description: in.get("Description"),
						Purpose:     in.get("Purpose"),
						Environment: in.get("Environment"),
						SetDefault:  in.yes("Make default"),
					})
					if err != nil {
						return "", err
					}
					return "Updated project " + p.Name, nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete project " + sel.Name + "?\nIt must have no resources assigned."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.api.DeleteProject(ctx, sel.ID)
				},
			},
		},
	}
}

func projectResourcePane() pane {
	return pane{
		ID:      "projectresources",
		Title:   "Project resources",
		Columns: []table.Column{col("URN", 44), col("Status", 12), col("Assigned", 24)},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.api.ListProjectResources(ctx, parent.ID)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.URN, r.Status, r.AssignedAt))
				d.Items = append(d.Items, paneItem{ID: r.URN, Name: r.URN,
					Fields: map[string]string{"project": parent.ID}})
			}
			d.Note = "resources assigned to " + parent.Name
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "a", Name: "Assign",
				Form: []fieldSpec{{Label: "URNs", Placeholder: "do:droplet:1234,do:volume:<uuid>"}},
				Confirm: func(_ paneItem, in formValues) string {
					return "Assign " + in.get("URNs") + " to this project?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					project := sel.field("project")
					if project == "" {
						return "", fmt.Errorf("no project in scope")
					}
					return "Assigned", c.api.AssignProjectResources(ctx, project, in.list("URNs"))
				},
			},
		},
	}
}

// ---- managed databases ---------------------------------------------------

func databasePane() pane {
	return pane{
		ID:     "databases",
		Title:  "Databases",
		Group:  "Infrastructure",
		Hotkey: "d",
		Columns: []table.Column{
			col("Name", 22), col("Engine", 8), col("Version", 8), col("Status", 10),
			col("Region", 8), col("Size", 18), col("Nodes", 6), col("Host", 30),
		},
		Child: "databasefirewall",
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.api.ListDatabases(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.Engine, r.Version, r.Status,
					r.Region, r.Size, itoa(r.NumNodes), r.Host))
				d.Items = append(d.Items, paneItem{ID: r.ID, Name: r.Name,
					Fields: map[string]string{"size": r.Size, "nodes": itoa(r.NumNodes)}})
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "app-db"},
					{Label: "Engine", Placeholder: "pg | mysql | redis | mongodb"},
					{Label: "Version", Placeholder: "optional"},
					{Label: "Size", Placeholder: "db-s-1vcpu-1gb"},
					{Label: "Region", Placeholder: "fra1"},
					{Label: "Nodes", Placeholder: "1"},
					{Label: "VPC UUID", Placeholder: "optional"},
					{Label: "Tags", Placeholder: "CSV, optional"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Create database cluster " + in.get("Name") + "?\nManaged databases are billed hourly."
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					nodes, _ := strconv.Atoi(in.get("Nodes"))
					db, err := c.api.CreateDatabase(ctx, do.CreateDatabaseReq{
						Name:     in.get("Name"),
						Engine:   in.get("Engine"),
						Version:  in.get("Version"),
						Size:     in.get("Size"),
						Region:   in.get("Region"),
						NumNodes: nodes,
						VPCUUID:  in.get("VPC UUID"),
						Tags:     in.list("Tags"),
					})
					if err != nil {
						return "", err
					}
					return "Created cluster " + db.Name, nil
				},
			},
			{
				Key: "e", Name: "Resize", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Size", Default: func(sel paneItem) string { return sel.field("size") }},
					{Label: "Nodes", Default: func(sel paneItem) string { return sel.field("nodes") }},
				},
				Confirm: func(sel paneItem, in formValues) string {
					return fmt.Sprintf("Resize %s to %s x%s?\nThe cluster restarts.", sel.Name, in.get("Size"), in.get("Nodes"))
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					nodes, _ := strconv.Atoi(in.get("Nodes"))
					return "Resize requested", c.api.ResizeDatabase(ctx, sel.ID, in.get("Size"), nodes)
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Destroy database cluster " + sel.Name + "?\nAll data is lost. This cannot be undone."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.api.DeleteDatabase(ctx, sel.ID)
				},
			},
		},
		Detail: func(ctx context.Context, c paneCtx, sel paneItem) (string, error) {
			db, err := c.api.GetDatabase(ctx, sel.ID)
			if err != nil {
				return "", err
			}
			var b strings.Builder
			fmt.Fprintf(&b, "ID: %s\nName: %s\nEngine: %s %s\nStatus: %s\nRegion: %s\nSize: %s x%d\n",
				db.ID, db.Name, db.EngineSlug, db.VersionSlug, db.Status, db.RegionSlug, db.SizeSlug, db.NumNodes)
			fmt.Fprintf(&b, "Databases: %s\nTags: %s\n", strings.Join(db.DBNames, ","), strings.Join(db.Tags, ","))
			if conn := db.Connection; conn != nil {
				fmt.Fprintf(&b, "\nConnection\n  host: %s\n  port: %d\n  user: %s\n  database: %s\n  ssl: %s\n  uri: %s\n",
					conn.Host, conn.Port, conn.User, conn.Database, yesNo(conn.SSL), conn.URI)
			}
			if conn := db.PrivateConnection; conn != nil {
				fmt.Fprintf(&b, "\nPrivate connection\n  host: %s\n  port: %d\n", conn.Host, conn.Port)
			}
			return b.String(), nil
		},
	}
}

// databaseFirewallPane is the cluster's trusted-source list. The API has no
// add/remove, only a whole-set PUT, so both actions re-send the full list.
func databaseFirewallPane() pane {
	return pane{
		ID:      "databasefirewall",
		Title:   "Trusted sources",
		Columns: []table.Column{col("Type", 12), col("Value", 44), col("Created", 24)},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rules, err := c.api.GetDatabaseFirewall(ctx, parent.ID)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rules {
				d.Rows = append(d.Rows, row(r.Type, r.Value, r.Created))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Type + ":" + r.Value,
					Fields: map[string]string{"cluster": parent.ID, "type": r.Type, "value": r.Value}})
			}
			d.Note = "trusted sources for " + parent.Name + " — the API replaces the whole set on every change"
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Add source",
				Form: []fieldSpec{{Label: "Sources", Placeholder: "ip_addr:1.2.3.4,tag:web,droplet:1234"}},
				Confirm: func(_ paneItem, in formValues) string {
					return "Add trusted sources " + in.get("Sources") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					cluster := sel.field("cluster")
					if cluster == "" {
						return "", fmt.Errorf("no cluster in scope")
					}
					existing, err := c.api.GetDatabaseFirewall(ctx, cluster)
					if err != nil {
						return "", err
					}
					next := append(existing, do.ParseDatabaseFirewallCSV(in.get("Sources"))...)
					return "Trusted sources updated", c.api.SetDatabaseFirewall(ctx, cluster, next)
				},
			},
			{
				Key: "d", Name: "Remove source", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Remove trusted source " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					cluster := sel.field("cluster")
					existing, err := c.api.GetDatabaseFirewall(ctx, cluster)
					if err != nil {
						return "", err
					}
					kept := existing[:0]
					for _, r := range existing {
						if r.UUID != sel.ID {
							kept = append(kept, r)
						}
					}
					return "Trusted source removed", c.api.SetDatabaseFirewall(ctx, cluster, kept)
				},
			},
		},
	}
}

// ---- account-wide action feed -------------------------------------------

func actionPane() pane {
	return pane{
		ID:     "actions",
		Title:  "Activity",
		Group:  "Account",
		Hotkey: "a",
		Columns: []table.Column{
			col("ID", 11), col("Type", 22), col("Status", 11),
			col("Resource", 22), col("Region", 8), col("Started", 22), col("Took", 10),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.api.ListActions(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				resource := r.ResourceType
				if r.ResourceID != 0 {
					resource = fmt.Sprintf("%s %d", r.ResourceType, r.ResourceID)
				}
				d.Rows = append(d.Rows, row(itoa(r.ID), r.Type, r.Status, resource, r.Region, r.StartedAt, r.Duration))
				d.Items = append(d.Items, paneItem{ID: itoa(r.ID), Name: r.Type})
			}
			d.Note = "the account's durable action history, newest first"
			return d, nil
		},
		Detail: func(ctx context.Context, c paneCtx, sel paneItem) (string, error) {
			id, err := strconv.Atoi(sel.ID)
			if err != nil {
				return "", err
			}
			a, err := c.api.GetAction(ctx, id)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("ID: %d\nType: %s\nStatus: %s\nResource: %s %d\nRegion: %s\nStarted: %s\nCompleted: %s\nDuration: %s",
				a.ID, a.Type, a.Status, a.ResourceType, a.ResourceID, a.Region, a.StartedAt, a.CompletedAt, a.Duration), nil
		},
	}
}

// ---- catalogues ----------------------------------------------------------

func regionPane() pane {
	return pane{
		ID:      "regions",
		Title:   "Regions",
		Group:   "Account",
		Hotkey:  "R",
		Columns: []table.Column{col("Slug", 10), col("Name", 24), col("Available", 10), col("Sizes", 7), col("Features", 44)},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.api.ListRegions(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Slug, r.Name, yesNo(r.Available), itoa(r.SizeCount), r.Features))
				d.Items = append(d.Items, paneItem{ID: r.Slug, Name: r.Name})
			}
			return d, nil
		},
	}
}

func sizePane() pane {
	return pane{
		ID:     "sizes",
		Title:  "Droplet sizes",
		Group:  "Account",
		Hotkey: "z",
		Columns: []table.Column{
			col("Slug", 24), col("vCPU", 6), col("Memory", 9), col("Disk", 7),
			col("$/mo", 8), col("$/hr", 10), col("GPU", 16), col("Available", 10),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.api.ListSizes(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Slug, itoa(r.VCPUs),
					fmt.Sprintf("%d MB", r.MemoryMB), fmt.Sprintf("%d GB", r.DiskGB),
					fmt.Sprintf("%.2f", r.PriceMonthly), fmt.Sprintf("%.5f", r.PriceHourly),
					r.GPU, yesNo(r.Available)))
				d.Items = append(d.Items, paneItem{ID: r.Slug, Name: r.Slug,
					Detail: fmt.Sprintf("Slug: %s\n%s\nvCPUs: %d\nMemory: %d MB\nDisk: %d GB\nTransfer: %.1f TB\nPrice: $%.2f/mo, $%.5f/hr\nGPU: %s\nRegions (%d): %s",
						r.Slug, r.Description, r.VCPUs, r.MemoryMB, r.DiskGB, r.TransferTB,
						r.PriceMonthly, r.PriceHourly, orDash(r.GPU), r.RegionCount, r.Regions)})
			}
			return d, nil
		},
	}
}

// ---- SSH keys ------------------------------------------------------------

func sshKeyPane() pane {
	return pane{
		ID:      "sshkeys",
		Title:   "SSH keys",
		Group:   "Account",
		Hotkey:  "k",
		Columns: []table.Column{col("ID", 10), col("Name", 30), col("Fingerprint", 50)},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.api.ListSSHKeys(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(itoa(r.ID), r.Name, r.Fingerprint))
				d.Items = append(d.Items, paneItem{ID: itoa(r.ID), Name: r.Name,
					Detail: fmt.Sprintf("ID: %d\nName: %s\nFingerprint: %s\n\n%s", r.ID, r.Name, r.Fingerprint, r.PublicKey)})
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Add key",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "laptop"},
					{Label: "Public key", Placeholder: "ssh-ed25519 AAAA..."},
				},
				Confirm: func(_ paneItem, in formValues) string { return "Add SSH key " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					k, err := c.api.CreateSSHKey(ctx, in.get("Name"), in.get("Public key"))
					if err != nil {
						return "", err
					}
					return "Added SSH key " + k.Name, nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete SSH key " + sel.Name + "?\nDroplets already built with it keep working."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					id, err := strconv.Atoi(sel.ID)
					if err != nil {
						return "", err
					}
					return "Deleted " + sel.Name, c.api.DeleteSSHKey(ctx, id)
				},
			},
		},
	}
}

// ---- Spaces access keys --------------------------------------------------

func spacesKeyPane() pane {
	return pane{
		ID:      "spaceskeys",
		Title:   "Spaces keys",
		Group:   "Account",
		Hotkey:  "s",
		Columns: []table.Column{col("Name", 26), col("Access key", 26), col("Grants", 34), col("Created", 22)},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.api.ListSpacesKeys(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.AccessKey, r.Grants, r.Created))
				d.Items = append(d.Items, paneItem{ID: r.AccessKey, Name: r.Name})
			}
			d.Note = "a key's secret is shown once, when it is created"
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "backups"},
					{Label: "Grants", Placeholder: "bucket:readwrite,other:read — blank means full access"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Create Spaces key " + in.get("Name") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					k, err := c.api.CreateSpacesKey(ctx, in.get("Name"), do.ParseSpacesGrants(in.get("Grants")))
					if err != nil {
						return "", err
					}
					// The secret never appears again, so it goes into the ops
					// log where the user can still copy it.
					return fmt.Sprintf("Created key %s — access %s secret %s", k.Name, k.AccessKey, k.SecretKey), nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete Spaces key " + sel.Name + "?\nAnything using it stops working immediately."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.api.DeleteSpacesKey(ctx, sel.ID)
				},
			},
		},
	}
}

// ---- shared helpers ------------------------------------------------------

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

// godoForwardingRule rebuilds the API's own rule object from a row, which is
// what a removal has to match field for field.
func godoForwardingRule(sel paneItem) godo.ForwardingRule {
	entryPort, _ := strconv.Atoi(sel.field("entry_port"))
	targetPort, _ := strconv.Atoi(sel.field("target_port"))
	return godo.ForwardingRule{
		EntryProtocol:  sel.field("entry_protocol"),
		EntryPort:      entryPort,
		TargetProtocol: sel.field("target_protocol"),
		TargetPort:     targetPort,
		CertificateID:  sel.field("certificate_id"),
		TlsPassthrough: sel.field("tls_passthrough") == "yes",
	}
}
