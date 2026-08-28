package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/table"

	"github.com/nexusriot/do-droplets-tui/internal/gradient"
)

// Models: what is available to run, the full catalogue, routers and their
// presets, custom-model imports, model access keys and the Anthropic / OpenAI
// provider keys agents borrow.

func init() {
	registerPanes(
		modelPane(), modelCatalogPane(),
		modelRouterPane(), routerPresetPane(), routerTaskPresetPane(),
		customModelPane(),
		modelKeyPane(),
		providerKeyPane(), providerKeyAgentPane(),
	)
}

func modelPane() pane {
	return pane{
		ID:       "models",
		Title:    "Models",
		Group:    "Gradient AI",
		Hotkey:   "m",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 30), col("Inference name", 26), col("Provider", 12),
			col("Version", 9), col("Usecases", 26), col("Foundational", 12),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListModels(ctx, gradient.ListModelsOpts{})
			if err != nil {
				return paneData{}, err
			}
			return modelData(rows), nil
		},
	}
}

func modelCatalogPane() pane {
	return pane{
		ID:       "modelcatalog",
		Title:    "Model catalog",
		Group:    "Gradient AI",
		Hotkey:   "C",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 30), col("Inference name", 26), col("Provider", 12),
			col("Version", 9), col("Usecases", 26), col("Foundational", 12),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListModelCatalog(ctx)
			if err != nil {
				return paneData{}, err
			}
			return modelData(rows), nil
		},
		Detail: func(ctx context.Context, c paneCtx, sel paneItem) (string, error) {
			out, err := c.gradient.GetCatalogModel(ctx, sel.ID)
			if err != nil {
				return "", err
			}
			return kvLines(out), nil
		},
	}
}

func modelData(rows []gradient.ModelRow) paneData {
	var d paneData
	for _, r := range rows {
		d.Rows = append(d.Rows, row(r.Name, r.InferenceName, r.Provider,
			r.Version, r.Usecases, yesNo(r.IsFoundational)))
		d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name,
			Detail: fmt.Sprintf("UUID: %s\nName: %s\nInference name: %s\nProvider: %s\nVersion: %s\nUsecases: %s\nFoundational: %s\nUpload complete: %s\nAgreement: %s\nCreated: %s\nUpdated: %s",
				r.UUID, r.Name, r.InferenceName, r.Provider, r.Version, r.Usecases,
				yesNo(r.IsFoundational), yesNo(r.UploadComplete), orDash(r.AgreementName),
				r.CreatedAt, r.UpdatedAt)})
	}
	return d
}

func modelRouterPane() pane {
	return pane{
		ID:       "routers",
		Title:    "Model routers",
		Group:    "Gradient AI",
		Hotkey:   "o",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 26), col("Regions", 18), col("Fallback models", 34),
			col("Policies", 9), col("Created", 22),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListModelRouters(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.Regions, r.FallbackModels, itoa(r.PolicyCount), r.CreatedAt))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name})
			}
			return d, nil
		},
		Detail: func(ctx context.Context, c paneCtx, sel paneItem) (string, error) {
			out, err := c.gradient.GetModelRouter(ctx, sel.ID)
			if err != nil {
				return "", err
			}
			return kvLines(out), nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "cheap-first"},
					{Label: "Description", Placeholder: "optional"},
					{Label: "Fallback models", Placeholder: "CSV of model uuids"},
					{Label: "Regions", Placeholder: "CSV, optional"},
					{Label: "Policies", Placeholder: "JSON array or @file.json, optional"},
				},
				Confirm: func(_ paneItem, in formValues) string { return "Create router " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					policies, err := jsonField(in.get("Policies"))
					if err != nil {
						return "", err
					}
					list, _ := policies.([]any)
					r, err := c.gradient.CreateModelRouter(ctx, gradient.CreateRouterReq{
						Name:           in.get("Name"),
						Description:    in.get("Description"),
						FallbackModels: in.list("Fallback models"),
						Regions:        in.list("Regions"),
						Policies:       list,
					})
					if err != nil {
						return "", err
					}
					return "Created router " + r.Name, nil
				},
			},
			{
				Key: "e", Name: "Edit", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Name", Default: func(sel paneItem) string { return sel.Name }},
					{Label: "Description", Placeholder: "optional"},
					{Label: "Fallback models", Placeholder: "CSV of model uuids, optional"},
				},
				Confirm: func(sel paneItem, _ formValues) string { return "Update router " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					fields := map[string]any{}
					setIfChanged(fields, "name", in.get("Name"), sel.Name)
					if v := in.get("Description"); v != "" {
						fields["description"] = v
					}
					if v := in.list("Fallback models"); len(v) > 0 {
						fields["fallback_models"] = v
					}
					if len(fields) == 0 {
						return "Nothing changed", nil
					}
					return "Updated router", c.gradient.UpdateModelRouter(ctx, sel.ID, fields)
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string { return "Delete router " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteModelRouter(ctx, sel.ID)
				},
			},
		},
	}
}

func routerPresetPane() pane {
	return pane{
		ID:       "routerpresets",
		Title:    "Router presets",
		Group:    "Gradient AI",
		Hotkey:   "P",
		Requires: "gradient",
		Columns:  []table.Column{col("Preset", 80)},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListRouterPresets(ctx)
			if err != nil {
				return paneData{}, err
			}
			return looseData(rows), nil
		},
	}
}

func routerTaskPresetPane() pane {
	return pane{
		ID:       "routertaskpresets",
		Title:    "Router task presets",
		Group:    "Gradient AI",
		Hotkey:   "T",
		Requires: "gradient",
		Columns:  []table.Column{col("Preset", 80)},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListRouterTaskPresets(ctx)
			if err != nil {
				return paneData{}, err
			}
			return looseData(rows), nil
		},
	}
}

// looseData renders endpoints whose payload shape the API leaves open, showing
// the name (or slug) up front and the whole object behind Enter.
func looseData(rows []map[string]any) paneData {
	var d paneData
	for _, r := range rows {
		label := firstString(r, "name", "slug", "preset_name", "uuid")
		d.Rows = append(d.Rows, row(label))
		d.Items = append(d.Items, paneItem{ID: label, Name: label, Detail: kvLines(r)})
	}
	return d
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && v != "" {
			return v
		}
	}
	return fmt.Sprint(m)
}

func customModelPane() pane {
	return pane{
		ID:       "custommodels",
		Title:    "Custom models",
		Group:    "Gradient AI",
		Hotkey:   "U",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 26), col("Status", 14), col("Source", 14),
			col("Repo", 30), col("GPU region", 12),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListCustomModels(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.Status, r.SourceType, r.RepoID, r.GPURegion))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name})
			}
			return d, nil
		},
		Detail: func(ctx context.Context, c paneCtx, sel paneItem) (string, error) {
			out, err := c.gradient.GetCustomModel(ctx, sel.ID)
			if err != nil {
				return "", err
			}
			return kvLines(out), nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Import",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "my-finetune"},
					{Label: "Description", Placeholder: "optional"},
					{Label: "GPU region", Placeholder: "tor1"},
					{Label: "Source ref", Placeholder: `{"source_type":"hugging_face","repo_id":"org/model","hf_token":"..."}`},
					{Label: "Accept terms", Placeholder: "y/n"},
					{Label: "Accept HF token storage", Placeholder: "y/n — importing from HF stores the token"},
					{Label: "Tags", Placeholder: "CSV, optional"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Import custom model " + in.get("Name") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					sourceRef, err := jsonField(in.get("Source ref"))
					if err != nil {
						return "", err
					}
					accept := in.yes("Accept terms")
					hf := in.yes("Accept HF token storage")
					out, err := c.gradient.ImportCustomModel(ctx, gradient.ImportCustomModelReq{
						Name:                 in.get("Name"),
						Description:          in.get("Description"),
						PreferredGPURegion:   in.get("GPU region"),
						SourceRef:            sourceRef,
						Tags:                 in.list("Tags"),
						AcceptTerms:          &accept,
						AcceptHFTokenStorage: &hf,
					})
					if err != nil {
						return "", err
					}
					return "Import started: " + firstString(out, "uuid", "name"), nil
				},
			},
			{
				Key: "e", Name: "Edit metadata", NeedsSel: true,
				Form: []fieldSpec{{Label: "Metadata", Placeholder: `{"description":"..."} or @file.json`}},
				Confirm: func(sel paneItem, _ formValues) string {
					return "Update metadata for " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					v, err := jsonField(in.get("Metadata"))
					if err != nil {
						return "", err
					}
					fields, ok := v.(map[string]any)
					if !ok {
						return "", fmt.Errorf("metadata must be a JSON object")
					}
					return "Metadata updated", c.gradient.UpdateCustomModelMetadata(ctx, sel.ID, fields)
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string { return "Delete custom model " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteCustomModel(ctx, sel.ID)
				},
			},
		},
	}
}

func modelKeyPane() pane {
	return pane{
		ID:       "modelkeys",
		Title:    "Model access keys",
		Group:    "Gradient AI",
		Hotkey:   "y",
		Requires: "gradient",
		Columns:  []table.Column{col("Name", 28), col("UUID", 38), col("Created by", 26), col("Created", 22)},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListModelAPIKeys(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.UUID, r.CreatedBy, r.CreatedAt))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name})
			}
			d.Note = "these are the keys the inference playground authenticates with"
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form:    []fieldSpec{{Label: "Name", Placeholder: "tui"}},
				Confirm: func(_ paneItem, in formValues) string { return "Create model key " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					k, err := c.gradient.CreateModelAPIKey(ctx, in.get("Name"))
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
					_, err := c.gradient.UpdateModelAPIKey(ctx, sel.ID, in.get("Name"))
					return "Renamed", err
				},
			},
			{
				Key: "R", Name: "Regenerate", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Regenerate " + sel.Name + "?\nThe current secret stops working immediately."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					k, err := c.gradient.RegenerateModelAPIKey(ctx, sel.ID)
					if err != nil {
						return "", err
					}
					return "New secret " + k.SecretKey, nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string { return "Delete model key " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteModelAPIKey(ctx, sel.ID)
				},
			},
		},
	}
}

// providerKeyPane covers both Anthropic and OpenAI; the provider is a column
// rather than two near-identical panes, because the API shapes are identical.
func providerKeyPane() pane {
	return pane{
		ID:       "providerkeys",
		Title:    "Provider keys",
		Group:    "Gradient AI",
		Hotkey:   "i",
		Requires: "gradient",
		Columns:  []table.Column{col("Provider", 12), col("Name", 26), col("UUID", 38), col("Created", 22)},
		Child:    "providerkeyagents",
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			var d paneData
			for _, provider := range gradient.Providers {
				rows, err := c.gradient.ListProviderKeys(ctx, provider)
				if err != nil {
					// One provider being unavailable should not hide the other.
					d.Note = strings.TrimSpace(d.Note + " " + provider + ": " + err.Error())
					continue
				}
				for _, r := range rows {
					d.Rows = append(d.Rows, row(provider, r.Name, r.UUID, r.CreatedAt))
					d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name,
						Fields: map[string]string{"provider": provider}})
				}
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Add key",
				Form: []fieldSpec{
					{Label: "Provider", Placeholder: "anthropic | openai"},
					{Label: "Name", Placeholder: "prod"},
					{Label: "API key", Placeholder: "the provider's own key"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Store a " + in.get("Provider") + " key named " + in.get("Name") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					k, err := c.gradient.CreateProviderKey(ctx, in.get("Provider"), in.get("Name"), in.get("API key"))
					if err != nil {
						return "", err
					}
					return "Stored key " + k.Name, nil
				},
			},
			{
				Key: "e", Name: "Edit", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Name", Default: func(sel paneItem) string { return sel.Name }},
					{Label: "API key", Placeholder: "blank keeps the stored key"},
				},
				Confirm: func(sel paneItem, _ formValues) string { return "Update provider key " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					return "Updated", c.gradient.UpdateProviderKey(ctx, sel.field("provider"), sel.ID,
						in.get("Name"), in.get("API key"))
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete provider key " + sel.Name + "?\nAgents using it stop working — check the agents list first."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteProviderKey(ctx, sel.field("provider"), sel.ID)
				},
			},
		},
	}
}

func providerKeyAgentPane() pane {
	return pane{
		ID:       "providerkeyagents",
		Title:    "Agents using this key",
		Requires: "gradient",
		Columns:  []table.Column{col("Name", 28), col("UUID", 38), col("Model", 22), col("Region", 8)},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.ListProviderKeyAgents(ctx, parent.field("provider"), parent.ID)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.UUID, r.Model, r.Region))
				d.Items = append(d.Items, agentItem(r))
			}
			d.Note = "agents that would break if " + parent.Name + " were deleted"
			return d, nil
		},
	}
}
