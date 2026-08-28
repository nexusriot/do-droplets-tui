package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/table"

	"github.com/nexusriot/do-droplets-tui/internal/gradient"
	"github.com/nexusriot/do-droplets-tui/internal/inference"
)

// Dedicated GPU inference deployments, managed vector databases, and the
// batch-inference job queue.

func init() {
	registerPanes(
		dedicatedPane(), dedicatedDetailPane(), acceleratorPane(), dedicatedTokenPane(), dedicatedSizePane(),
		vectorDBPane(), vectorDBBackupPane(),
		batchPane(),
	)
}

// ---- dedicated inference -------------------------------------------------

func dedicatedPane() pane {
	return pane{
		ID:       "dedicated",
		Title:    "Dedicated GPU",
		Group:    "Gradient AI",
		Hotkey:   "G",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 24), col("Region", 8), col("Status", 12),
			col("Models", 28), col("Accel", 6), col("Public", 7), col("Endpoint", 30),
		},
		Child: "dedicatedsections",
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListDedicatedInferences(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.Region, r.Status, r.Models,
					itoa(r.Accelerators), r.PublicEndpoint, r.Endpoint))
				d.Items = append(d.Items, paneItem{ID: r.ID, Name: r.Name,
					Fields: map[string]string{"deployment": r.ID, "deployment_name": r.Name}})
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form: []fieldSpec{
					{Label: "Spec", Placeholder: `{"name":"...","region":"tor1","model_deployments":[...]} or @spec.json`},
					{Label: "Access tokens", Placeholder: "JSON or @file.json, optional"},
				},
				Confirm: func(_ paneItem, _ formValues) string {
					return "Create this dedicated GPU deployment?\nDedicated accelerators bill by the hour while they run."
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					v, err := jsonField(in.get("Spec"))
					if err != nil {
						return "", err
					}
					spec, ok := v.(map[string]any)
					if !ok {
						return "", fmt.Errorf("the spec must be a JSON object")
					}
					tokens, err := jsonField(in.get("Access tokens"))
					if err != nil {
						return "", err
					}
					out, err := c.gradient.CreateDedicatedInference(ctx, gradient.CreateDedicatedReq{
						Spec: spec, AccessTokens: tokens,
					})
					if err != nil {
						return "", err
					}
					return "Created deployment " + firstString(out, "id", "uuid", "name"), nil
				},
			},
			{
				Key: "e", Name: "Update", NeedsSel: true,
				Form:    []fieldSpec{{Label: "Patch", Placeholder: "JSON object or @file.json"}},
				Confirm: func(sel paneItem, _ formValues) string { return "Update deployment " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					v, err := jsonField(in.get("Patch"))
					if err != nil {
						return "", err
					}
					fields, ok := v.(map[string]any)
					if !ok {
						return "", fmt.Errorf("the patch must be a JSON object")
					}
					return "Updated", c.gradient.UpdateDedicatedInference(ctx, sel.ID, fields)
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete dedicated deployment " + sel.Name + "?\nIts accelerators are released."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteDedicatedInference(ctx, sel.ID)
				},
			},
			{
				Key: "A", Name: "CA certificate", NeedsSel: true, ReadOnly: true,
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					out, err := c.gradient.GetDedicatedCA(ctx, sel.ID)
					if err != nil {
						return "", err
					}
					return "CA: " + shorten(strings.ReplaceAll(strings.TrimSpace(kvLines(out)), "\n", " "), 160), nil
				},
			},
		},
	}
}

func dedicatedDetailPane() pane {
	return pane{
		ID:        "dedicatedsections",
		Title:     "Deployment",
		Requires:  "gradient",
		Columns:   []table.Column{col("Section", 20), col("What's there", 56)},
		ChildFunc: func(sel paneItem) string { return sel.ID },
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			sections := []struct{ id, name, desc string }{
				{"accelerators", "Accelerators", "the GPUs backing each model deployment"},
				{"dedicatedtokens", "Access tokens", "tokens that authenticate against this endpoint"},
			}
			var d paneData
			for _, s := range sections {
				d.Rows = append(d.Rows, row(s.name, s.desc))
				d.Items = append(d.Items, paneItem{ID: s.id, Name: s.name,
					Fields: map[string]string{
						"deployment":      parent.field("deployment"),
						"deployment_name": parent.field("deployment_name"),
					}})
			}
			d.Note = parent.Name
			return d, nil
		},
	}
}

func acceleratorPane() pane {
	return pane{
		ID:       "accelerators",
		Title:    "Accelerators",
		Requires: "gradient",
		Columns:  []table.Column{col("ID", 38), col("Slug", 22), col("Scale", 7), col("Status", 12), col("Type", 12)},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.ListDedicatedAccelerators(ctx, parent.field("deployment"))
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.ID, r.Slug, itoa(r.Scale), r.Status, r.Type))
				d.Items = append(d.Items, paneItem{ID: r.ID, Name: r.Slug,
					Fields: map[string]string{"deployment": parent.field("deployment")}})
			}
			d.Note = "accelerators of " + parent.field("deployment_name")
			return d, nil
		},
		Detail: func(ctx context.Context, c paneCtx, sel paneItem) (string, error) {
			out, err := c.gradient.GetDedicatedAccelerator(ctx, sel.field("deployment"), sel.ID)
			if err != nil {
				return "", err
			}
			return kvLines(out), nil
		},
	}
}

func dedicatedTokenPane() pane {
	return pane{
		ID:       "dedicatedtokens",
		Title:    "Deployment tokens",
		Requires: "gradient",
		Columns:  []table.Column{col("Name", 26), col("ID", 38), col("Created", 22), col("Expires", 22), col("Last used", 22)},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.ListDedicatedTokens(ctx, parent.field("deployment"))
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.ID, r.CreatedAt, r.ExpiresAt, r.LastUsedAt))
				d.Items = append(d.Items, paneItem{ID: r.ID, Name: r.Name,
					Fields: map[string]string{"deployment": parent.field("deployment")}})
			}
			d.Note = "tokens for " + parent.field("deployment_name")
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form:    []fieldSpec{{Label: "Name", Placeholder: "ci"}},
				Confirm: func(_ paneItem, in formValues) string { return "Create token " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					out, err := c.gradient.CreateDedicatedToken(ctx, sel.field("deployment"), in.get("Name"))
					if err != nil {
						return "", err
					}
					return "Created token: " + strings.ReplaceAll(strings.TrimSpace(kvLines(out)), "\n", "  "), nil
				},
			},
			{
				Key: "d", Name: "Revoke", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Revoke token " + sel.Name + "?\nAnything using it stops working immediately."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Revoked " + sel.Name, c.gradient.RevokeDedicatedToken(ctx, sel.field("deployment"), sel.ID)
				},
			},
		},
	}
}

func dedicatedSizePane() pane {
	return pane{
		ID:       "dedicatedsizes",
		Title:    "GPU sizes",
		Group:    "Gradient AI",
		Hotkey:   "Z",
		Requires: "gradient",
		Columns: []table.Column{
			col("Slug", 24), col("GPUs", 6), col("GPU model", 18), col("Memory", 10),
			col("vCPU", 6), col("$/hr", 9), col("Available", 10),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListDedicatedSizes(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Slug, itoa(r.GPUs), r.GPUModel,
					fmt.Sprintf("%d GiB", r.MemoryGiB), itoa(r.VCPUs),
					fmt.Sprintf("%.3f", r.PricePerHour), yesNo(r.Available)))
				d.Items = append(d.Items, paneItem{ID: r.Slug, Name: r.Slug,
					Detail: fmt.Sprintf("Slug: %s\nName: %s\nGPUs: %d x %s\nMemory: %d GiB\nvCPUs: %d\nPrice: $%.3f/hr\nRegions: %s\nAvailable: %s",
						r.Slug, r.Name, r.GPUs, r.GPUModel, r.MemoryGiB, r.VCPUs,
						r.PricePerHour, r.Regions, yesNo(r.Available))})
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "G", Name: "GPU config", ReadOnly: true,
				Run: func(ctx context.Context, c paneCtx, _ paneItem, _ formValues) (string, error) {
					out, err := c.gradient.GetDedicatedGPUModelConfig(ctx)
					if err != nil {
						return "", err
					}
					return shorten(strings.ReplaceAll(strings.TrimSpace(kvLines(out)), "\n", "  "), 200), nil
				},
			},
		},
	}
}

// ---- vector databases ----------------------------------------------------

func vectorDBPane() pane {
	return pane{
		ID:       "vectordbs",
		Title:    "Vector databases",
		Group:    "Gradient AI",
		Hotkey:   "v",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 24), col("Region", 8), col("Size", 16),
			col("Status", 12), col("Host", 32), col("Port", 7),
		},
		Child: "vectordbbackups",
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListVectorDatabases(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.Region, r.Size, r.Status, r.Host, r.Port))
				d.Items = append(d.Items, paneItem{ID: r.ID, Name: r.Name,
					Fields: map[string]string{"vectordb": r.ID, "vectordb_name": r.Name, "size": r.Size,
						"tags": strings.Join(r.Tags, ",")}})
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "embeddings"},
					{Label: "Region", Placeholder: "tor1"},
					{Label: "Size", Placeholder: "plan slug"},
					{Label: "Project ID", Placeholder: "optional"},
					{Label: "Tags", Placeholder: "CSV, optional"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Create vector database " + in.get("Name") + "?\nIt is billed while it runs."
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					v, err := c.gradient.CreateVectorDatabase(ctx, gradient.CreateVectorDBReq{
						Name:      in.get("Name"),
						Region:    in.get("Region"),
						Size:      in.get("Size"),
						ProjectID: in.get("Project ID"),
						Tags:      in.list("Tags"),
					})
					if err != nil {
						return "", err
					}
					if v == nil {
						return "Created", nil
					}
					return "Created vector database " + v.Name, nil
				},
			},
			{
				Key: "e", Name: "Resize", NeedsSel: true,
				Form: []fieldSpec{{Label: "Size", Default: func(sel paneItem) string { return sel.field("size") }}},
				Confirm: func(sel paneItem, in formValues) string {
					return "Resize " + sel.Name + " to " + in.get("Size") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					return "Resize requested", c.gradient.ResizeVectorDatabase(ctx, sel.ID, in.get("Size"))
				},
			},
			{
				Key: "T", Name: "Set tags", NeedsSel: true,
				Form: []fieldSpec{{Label: "Tags", Default: func(sel paneItem) string { return sel.field("tags") },
					Placeholder: "CSV — this replaces the whole set; empty clears it"}},
				Confirm: func(sel paneItem, in formValues) string {
					return "Replace the tags on " + sel.Name + " with " + orDash(in.get("Tags")) + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					// An empty list must reach the API as [] to clear the tags,
					// which is why this passes a non-nil slice.
					tags := in.list("Tags")
					if tags == nil {
						tags = []string{}
					}
					return "Tags set", c.gradient.SetVectorDatabaseTags(ctx, sel.ID, tags)
				},
			},
			{
				Key: "K", Name: "Credentials", NeedsSel: true, ReadOnly: true,
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					out, err := c.gradient.GetVectorDatabaseCredentials(ctx, sel.ID)
					if err != nil {
						return "", err
					}
					return strings.ReplaceAll(strings.TrimSpace(kvLines(out)), "\n", "  "), nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete vector database " + sel.Name + "?\nAll stored vectors are lost."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteVectorDatabase(ctx, sel.ID)
				},
			},
		},
		Detail: func(ctx context.Context, c paneCtx, sel paneItem) (string, error) {
			out, err := c.gradient.GetVectorDatabase(ctx, sel.ID)
			if err != nil {
				return "", err
			}
			return kvLines(out), nil
		},
	}
}

func vectorDBBackupPane() pane {
	return pane{
		ID:       "vectordbbackups",
		Title:    "Vector DB backups",
		Requires: "gradient",
		Columns:  []table.Column{col("ID", 38), col("Created", 24), col("Size", 12), col("Status", 12)},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.ListVectorDatabaseBackups(ctx, parent.field("vectordb"))
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.ID, r.CreatedAt, fmt.Sprintf("%.1f GiB", r.SizeGiB), r.Status))
				d.Items = append(d.Items, paneItem{ID: r.ID, Name: r.ID,
					Fields: map[string]string{"vectordb": parent.field("vectordb")}})
			}
			d.Note = "backups of " + parent.field("vectordb_name")
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "R", Name: "Restore", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Restore from backup " + shorten(sel.ID, 20) + "?\nThe database's current contents are replaced."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Restore started", c.gradient.RestoreVectorDatabase(ctx, sel.field("vectordb"), sel.ID)
				},
			},
			{
				Key: "S", Name: "Restore status", NeedsSel: true, ReadOnly: true,
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					out, err := c.gradient.GetVectorDatabaseRestoreStatus(ctx, sel.field("vectordb"), sel.ID)
					if err != nil {
						return "", err
					}
					return strings.ReplaceAll(strings.TrimSpace(kvLines(out)), "\n", "  "), nil
				},
			},
		},
	}
}

// ---- batch inference -----------------------------------------------------

func batchPane() pane {
	return pane{
		ID:       "batches",
		Title:    "Batch jobs",
		Group:    "Inference",
		Hotkey:   "B",
		Requires: "inference",
		Columns: []table.Column{
			col("Batch", 30), col("Status", 14), col("Provider", 10),
			col("Requests", 16), col("Window", 8), col("Created", 22),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.inference.ListBatches(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.BatchID, r.Status, r.Provider,
					fmt.Sprintf("%d ok / %d fail / %d", r.Completed, r.Failed, r.Total),
					r.CompletionWindow, r.CreatedAt))
				d.Items = append(d.Items, paneItem{ID: r.BatchID, Name: r.BatchID})
			}
			d.Note = "submit a .jsonl with `c`; results download with `w`"
			return d, nil
		},
		Detail: func(ctx context.Context, c paneCtx, sel paneItem) (string, error) {
			b, err := c.inference.GetBatch(ctx, sel.ID)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("Batch: %s\nStatus: %s\nProvider: %s\nEndpoint: %s\nFile: %s\nWindow: %s\nRequests: %d total, %d completed, %d failed\nCreated: %s\nCompleted: %s\nExpires: %s",
				b.BatchID, b.Status, b.Provider, orDash(b.Endpoint), b.FileID, b.CompletionWindow,
				b.Total, b.Completed, b.Failed, b.CreatedAt, orDash(b.CompletedAt), orDash(b.ExpiresAt)), nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Submit",
				Form: []fieldSpec{
					{Label: "Local .jsonl", Placeholder: "/path/to/requests.jsonl"},
					{Label: "Provider", Placeholder: "openai | anthropic"},
					{Label: "Endpoint", Placeholder: "/v1/chat/completions (openai only)"},
					{Label: "Completion window", Placeholder: "24h"},
					{Label: "Request ID", Placeholder: "idempotency key — a retry returns the same job"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Submit " + in.get("Local .jsonl") + " as a batch job?"
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					b, err := c.inference.SubmitBatch(ctx, in.get("Local .jsonl"), inference.CreateBatchOptions{
						Provider:  in.get("Provider"),
						Endpoint:  in.get("Endpoint"),
						Window:    in.get("Completion window"),
						RequestID: in.get("Request ID"),
					})
					if err != nil {
						return "", err
					}
					return "Submitted batch " + b.BatchID, nil
				},
			},
			{
				Key: "x", Name: "Cancel", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string { return "Cancel batch " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Cancelled", c.inference.CancelBatch(ctx, sel.ID)
				},
			},
			{
				Key: "w", Name: "Download results", NeedsSel: true, ReadOnly: true,
				Form: []fieldSpec{{Label: "Save prefix", Placeholder: "blank = the batch id"}},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					res, err := c.inference.GetBatchResults(ctx, sel.ID)
					if err != nil {
						return "", err
					}
					prefix := in.get("Save prefix")
					if prefix == "" {
						prefix = sel.ID
					}
					var saved []string
					if res.OutputFileURL != "" {
						dest := prefix + "-output.jsonl"
						if _, err := c.inference.DownloadBatchFile(ctx, res.OutputFileURL, dest); err != nil {
							return "", err
						}
						saved = append(saved, dest)
					}
					if res.ErrorFileURL != "" {
						dest := prefix + "-errors.jsonl"
						if _, err := c.inference.DownloadBatchFile(ctx, res.ErrorFileURL, dest); err != nil {
							return "", err
						}
						saved = append(saved, dest)
					}
					if len(saved) == 0 {
						return "No result files yet (status " + res.Status + ")", nil
					}
					return "Saved " + strings.Join(saved, ", "), nil
				},
			},
		},
	}
}
