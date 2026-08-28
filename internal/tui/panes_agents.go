package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/table"

	"github.com/nexusriot/do-droplets-tui/internal/gradient"
)

// Gradient AI agents and everything that hangs off one: knowledge bases,
// function routes, guardrails, child-agent routes, API keys and version
// history.

func init() {
	registerPanes(
		agentPane(), agentDetailPane(), agentKeyPane(), agentVersionPane(), agentChildPane(),
		gradientRegionPane(),
	)
}

func agentPane() pane {
	return pane{
		ID:       "agents",
		Title:    "Agents",
		Group:    "Gradient AI",
		Hotkey:   "g",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 26), col("Model", 22), col("Region", 8), col("Visibility", 10),
			col("KBs", 5), col("Fns", 5), col("Children", 9), col("Status", 12),
		},
		Child: "agent",
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListAgents(ctx, false)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.Model, r.Region, r.Visibility,
					itoa(r.KnowledgeBases), itoa(r.Functions), itoa(r.ChildAgents), r.DeploymentStatus))
				d.Items = append(d.Items, agentItem(r))
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "support-bot"},
					{Label: "Instruction", Placeholder: "You are a support agent for ..."},
					{Label: "Model UUID", Placeholder: "from the Models pane"},
					{Label: "Project ID", Placeholder: "optional"},
					{Label: "Region", Placeholder: "tor1"},
					{Label: "Knowledge base UUIDs", Placeholder: "CSV, optional"},
					{Label: "Tags", Placeholder: "CSV, optional"},
				},
				Confirm: func(_ paneItem, in formValues) string { return "Create agent " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					a, err := c.gradient.CreateAgent(ctx, gradient.CreateAgentReq{
						Name:               in.get("Name"),
						Instruction:        in.get("Instruction"),
						ModelUUID:          in.get("Model UUID"),
						ProjectID:          in.get("Project ID"),
						Region:             in.get("Region"),
						KnowledgeBaseUUIDs: in.list("Knowledge base UUIDs"),
						Tags:               in.list("Tags"),
					})
					if err != nil {
						return "", err
					}
					return "Created agent " + a.Name, nil
				},
			},
			{
				Key: "e", Name: "Edit", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Name", Default: func(sel paneItem) string { return sel.Name }},
					{Label: "Instruction", Default: func(sel paneItem) string { return sel.field("instruction") }},
					{Label: "Description", Default: func(sel paneItem) string { return sel.field("description") }},
					{Label: "Model UUID", Default: func(sel paneItem) string { return sel.field("model_uuid") }},
				},
				Confirm: func(sel paneItem, _ formValues) string { return "Update agent " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					fields := map[string]any{}
					setIfChanged(fields, "name", in.get("Name"), sel.Name)
					setIfChanged(fields, "instruction", in.get("Instruction"), sel.field("instruction"))
					setIfChanged(fields, "description", in.get("Description"), sel.field("description"))
					setIfChanged(fields, "model_uuid", in.get("Model UUID"), sel.field("model_uuid"))
					if len(fields) == 0 {
						return "Nothing changed", nil
					}
					a, err := c.gradient.UpdateAgent(ctx, sel.ID, fields)
					if err != nil {
						return "", err
					}
					return "Updated agent " + a.Name, nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete agent " + sel.Name + "?\nIts deployment, keys and routes go with it."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteAgent(ctx, sel.ID)
				},
			},
			{
				Key: "v", Name: "Visibility", NeedsSel: true,
				Form: []fieldSpec{{Label: "Visibility", Placeholder: "private | public"}},
				Confirm: func(sel paneItem, in formValues) string {
					if strings.EqualFold(in.get("Visibility"), "public") {
						return "Make " + sel.Name + " PUBLIC?\nAnyone with the URL can then talk to it without a key."
					}
					return "Set " + sel.Name + " visibility to " + in.get("Visibility") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					return "Visibility set", c.gradient.SetAgentVisibility(ctx, sel.ID, in.get("Visibility"))
				},
			},
			{
				Key: "u", Name: "Usage", NeedsSel: true, ReadOnly: true,
				Form: []fieldSpec{
					{Label: "Start", Placeholder: "2026-08-01T00:00:00Z (optional)"},
					{Label: "Stop", Placeholder: "2026-08-27T00:00:00Z (optional)"},
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					usage, err := c.gradient.GetAgentUsage(ctx, sel.ID, in.get("Start"), in.get("Stop"))
					if err != nil {
						return "", err
					}
					return "usage: " + strings.ReplaceAll(strings.TrimSpace(kvLines(usage)), "\n", "  "), nil
				},
			},
			{
				Key: "K", Name: "Attach KB", NeedsSel: true,
				Form: []fieldSpec{{Label: "Knowledge base UUIDs", Placeholder: "CSV"}},
				Confirm: func(sel paneItem, in formValues) string {
					return "Attach knowledge base(s) " + in.get("Knowledge base UUIDs") + " to " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					return "Attached", c.gradient.AttachKnowledgeBases(ctx, sel.ID, in.list("Knowledge base UUIDs"))
				},
			},
			{
				Key: "x", Name: "Detach KB", NeedsSel: true,
				Form: []fieldSpec{{Label: "Knowledge base UUID", Placeholder: "one uuid"}},
				Confirm: func(sel paneItem, in formValues) string {
					return "Detach knowledge base " + in.get("Knowledge base UUID") + " from " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					return "Detached", c.gradient.DetachKnowledgeBase(ctx, sel.ID, in.get("Knowledge base UUID"))
				},
			},
			{
				Key: "G", Name: "Guardrail", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Guardrail UUID", Placeholder: "uuid"},
					{Label: "Detach", Placeholder: "y to detach instead of attach"},
				},
				Confirm: func(sel paneItem, in formValues) string {
					verb := "Attach"
					if in.yes("Detach") {
						verb = "Detach"
					}
					return verb + " guardrail " + in.get("Guardrail UUID") + " on " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					if in.yes("Detach") {
						return "Guardrail detached", c.gradient.DetachGuardrail(ctx, sel.ID, in.get("Guardrail UUID"))
					}
					return "Guardrail attached", c.gradient.AttachGuardrail(ctx, sel.ID, in.get("Guardrail UUID"))
				},
			},
			{
				Key: "F", Name: "Add function", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Function name", Placeholder: "lookup_order"},
					{Label: "Description", Placeholder: "what the agent uses it for"},
					{Label: "FaaS name", Placeholder: "namespace/action"},
					{Label: "FaaS namespace", Placeholder: "fn-..."},
					{Label: "Input schema", Placeholder: "JSON or @file.json"},
					{Label: "Output schema", Placeholder: "JSON or @file.json"},
				},
				Confirm: func(sel paneItem, in formValues) string {
					return "Add function " + in.get("Function name") + " to " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					input, err := jsonField(in.get("Input schema"))
					if err != nil {
						return "", err
					}
					output, err := jsonField(in.get("Output schema"))
					if err != nil {
						return "", err
					}
					return "Function added", c.gradient.AddAgentFunction(ctx, sel.ID, gradient.AgentFunctionReq{
						FunctionName:  in.get("Function name"),
						Description:   in.get("Description"),
						FaasName:      in.get("FaaS name"),
						FaasNamespace: in.get("FaaS namespace"),
						InputSchema:   input,
						OutputSchema:  output,
					})
				},
			},
		},
	}
}

func agentItem(r gradient.AgentRow) paneItem {
	return paneItem{
		ID:   r.UUID,
		Name: r.Name,
		Fields: map[string]string{
			"instruction": r.Instruction,
			"description": r.Description,
			"model_uuid":  r.ModelUUID,
			"url":         r.URL,
			"visibility":  r.Visibility,
			"region":      r.Region,
			"workspace":   r.WorkspaceUUID,
		},
		Detail: fmt.Sprintf("UUID: %s\nName: %s\nModel: %s (%s)\nRegion: %s\nProject: %s\nWorkspace: %s\nDeployment: %s %s\nURL: %s\nTags: %s\nCreated: %s\nUpdated: %s\n\nInstruction:\n%s",
			r.UUID, r.Name, r.Model, r.ModelUUID, r.Region, r.ProjectID, orDash(r.WorkspaceUUID),
			orDash(r.DeploymentStatus), orDash(r.Visibility), orDash(r.URL),
			strings.Join(r.Tags, ","), r.CreatedAt, r.UpdatedAt, r.Instruction),
	}
}

// agentDetailPane is the index of one agent's sub-resources.
func agentDetailPane() pane {
	return pane{
		ID:        "agent",
		Title:     "Agent",
		Requires:  "gradient",
		Columns:   []table.Column{col("Section", 22), col("What's there", 56)},
		ChildFunc: func(sel paneItem) string { return sel.ID },
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			sections := []struct{ id, name, desc string }{
				{"agentkeys", "API keys", "create, rename, regenerate and revoke this agent's keys"},
				{"agentversions", "Version history", "every applied revision, with rollback"},
				{"agentchildren", "Child agents", "routes this agent can delegate to"},
			}
			var d paneData
			for _, s := range sections {
				d.Rows = append(d.Rows, row(s.name, s.desc))
				d.Items = append(d.Items, paneItem{
					ID:     s.id,
					Name:   s.name,
					Fields: map[string]string{"agent": parent.ID, "agent_name": parent.Name},
				})
			}
			d.Note = fmt.Sprintf("%s — model %s | %s | %s",
				parent.Name, orDash(parent.field("model_uuid")),
				orDash(parent.field("visibility")), orDash(parent.field("url")))
			return d, nil
		},
	}
}

func agentKeyPane() pane {
	return pane{
		ID:       "agentkeys",
		Title:    "Agent API keys",
		Requires: "gradient",
		Columns:  []table.Column{col("Name", 28), col("UUID", 38), col("Created by", 26), col("Created", 22)},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.ListAgentAPIKeys(ctx, parent.field("agent"))
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.UUID, r.CreatedBy, r.CreatedAt))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name,
					Fields: map[string]string{"agent": parent.field("agent")}})
			}
			d.Note = "keys for " + parent.field("agent_name") + " — a secret is shown once, at creation"
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form:    []fieldSpec{{Label: "Name", Placeholder: "ci"}},
				Confirm: func(_ paneItem, in formValues) string { return "Create key " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					k, err := c.gradient.CreateAgentAPIKey(ctx, agentOf(sel), in.get("Name"))
					if err != nil {
						return "", err
					}
					return fmt.Sprintf("Created key %s — secret %s", k.Name, k.SecretKey), nil
				},
			},
			{
				Key: "e", Name: "Rename", NeedsSel: true,
				Form:    []fieldSpec{{Label: "Name", Default: func(sel paneItem) string { return sel.Name }}},
				Confirm: func(sel paneItem, in formValues) string { return "Rename key to " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					_, err := c.gradient.UpdateAgentAPIKey(ctx, agentOf(sel), sel.ID, in.get("Name"))
					return "Renamed", err
				},
			},
			{
				Key: "R", Name: "Regenerate", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Regenerate key " + sel.Name + "?\nThe current secret stops working immediately."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					k, err := c.gradient.RegenerateAgentAPIKey(ctx, agentOf(sel), sel.ID)
					if err != nil {
						return "", err
					}
					return "New secret " + k.SecretKey, nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string { return "Delete key " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteAgentAPIKey(ctx, agentOf(sel), sel.ID)
				},
			},
		},
	}
}

func agentVersionPane() pane {
	return pane{
		ID:       "agentversions",
		Title:    "Agent versions",
		Requires: "gradient",
		Columns: []table.Column{
			col("Applied", 8), col("Hash", 16), col("Name", 22),
			col("Model", 20), col("Trigger", 18), col("By", 24), col("Created", 22),
		},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.ListAgentVersions(ctx, parent.field("agent"))
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(yesNo(r.CurrentlyApplied), shorten(r.VersionHash, 16),
					r.Name, r.ModelName, r.Trigger, r.CreatedByEmail, r.CreatedAt))
				d.Items = append(d.Items, paneItem{ID: r.VersionHash, Name: r.Name,
					Fields: map[string]string{"agent": parent.field("agent")},
					Detail: fmt.Sprintf("Hash: %s\nApplied: %s\nModel: %s\nTrigger: %s\nBy: %s\nCreated: %s\n\nInstruction:\n%s",
						r.VersionHash, yesNo(r.CurrentlyApplied), r.ModelName, r.Trigger,
						r.CreatedByEmail, r.CreatedAt, r.Instruction)})
			}
			d.Note = "versions of " + parent.field("agent_name")
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "R", Name: "Rollback", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Roll the agent back to version " + shorten(sel.ID, 16) + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Rolled back", c.gradient.RollbackAgentVersion(ctx, agentOf(sel), sel.ID)
				},
			},
		},
	}
}

func agentChildPane() pane {
	return pane{
		ID:       "agentchildren",
		Title:    "Child agents",
		Requires: "gradient",
		Columns:  []table.Column{col("Name", 28), col("UUID", 38), col("Model", 22), col("Region", 8)},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.ListChildAgents(ctx, parent.field("agent"))
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.UUID, r.Model, r.Region))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name,
					Fields: map[string]string{"agent": parent.field("agent")}})
			}
			d.Note = "routes " + parent.field("agent_name") + " can delegate to"
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "a", Name: "Attach child",
				Form: []fieldSpec{
					{Label: "Child agent UUID", Placeholder: "uuid"},
					{Label: "Route name", Placeholder: "what the parent calls to hand over"},
					{Label: "If case", Placeholder: "when to route here"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Attach child " + in.get("Child agent UUID") + " as route " + in.get("Route name") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					return "Child attached", c.gradient.AttachChildAgent(ctx, agentOf(sel), in.get("Child agent UUID"),
						gradient.ChildAgentRoute{RouteName: in.get("Route name"), IfCase: in.get("If case")})
				},
			},
			{
				Key: "e", Name: "Edit route", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Route name", Placeholder: "new route name"},
					{Label: "If case", Placeholder: "new condition"},
				},
				Confirm: func(sel paneItem, _ formValues) string { return "Update the route to " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					return "Route updated", c.gradient.UpdateChildAgent(ctx, agentOf(sel), sel.ID,
						gradient.ChildAgentRoute{RouteName: in.get("Route name"), IfCase: in.get("If case")})
				},
			},
			{
				Key: "d", Name: "Detach", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string { return "Detach child agent " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Detached " + sel.Name, c.gradient.DetachChildAgent(ctx, agentOf(sel), sel.ID)
				},
			},
		},
	}
}

func gradientRegionPane() pane {
	return pane{
		ID:       "gradientregions",
		Title:    "Gradient regions",
		Group:    "Gradient AI",
		Hotkey:   "q",
		Requires: "gradient",
		Columns: []table.Column{
			col("Region", 10), col("Inference", 10), col("Batch", 8),
			col("Inference URL", 40), col("Stream URL", 40),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListRegions(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Region, yesNo(r.ServesInference), yesNo(r.ServesBatch),
					r.InferenceURL, r.StreamInferenceURL))
				d.Items = append(d.Items, paneItem{ID: r.Region, Name: r.Region})
			}
			return d, nil
		},
	}
}

// agentOf reads the agent uuid a child row was loaded under.
func agentOf(sel paneItem) string { return sel.field("agent") }

// setIfChanged only sends a field the user actually edited, so an untouched
// input never overwrites a server-side value with a stale copy.
func setIfChanged(fields map[string]any, key, value, original string) {
	if value != "" && value != original {
		fields[key] = value
	}
}
