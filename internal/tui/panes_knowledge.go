package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/table"

	"github.com/nexusriot/do-droplets-tui/internal/gradient"
)

// Knowledge bases, their data sources, and the indexing jobs that keep them
// current.

func init() {
	registerPanes(
		knowledgeBasePane(), dataSourcePane(),
		indexingJobPane(), indexingJobSourcePane(), kbIndexingJobPane(),
	)
}

func knowledgeBasePane() pane {
	return pane{
		ID:       "knowledgebases",
		Title:    "Knowledge bases",
		Group:    "Gradient AI",
		Hotkey:   "n",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 26), col("Region", 8), col("Last index", 14),
			col("Indexed at", 22), col("Database", 20), col("Public", 7),
		},
		Child: "datasources",
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListKnowledgeBases(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.Region, r.LastIndexingJobStatus,
					r.LastIndexedAt, shorten(r.DatabaseID, 20), yesNo(r.IsPublic)))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name,
					Fields: map[string]string{"kb": r.UUID, "kb_name": r.Name, "region": r.Region},
					Detail: fmt.Sprintf("UUID: %s\nName: %s\nRegion: %s\nProject: %s\nDatabase: %s\nEmbedding model: %s\nPublic: %s\nLast indexing job: %s (%s)\nTags: %s\nCreated: %s\nUpdated: %s",
						r.UUID, r.Name, r.Region, r.ProjectID, r.DatabaseID, r.EmbeddingModelUUID,
						yesNo(r.IsPublic), orDash(r.LastIndexingJobStatus), orDash(r.LastIndexedAt),
						strings.Join(r.Tags, ","), r.CreatedAt, r.UpdatedAt)})
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "product-docs"},
					{Label: "Region", Placeholder: "tor1"},
					{Label: "Project ID", Placeholder: "optional"},
					{Label: "Database ID", Placeholder: "existing OpenSearch cluster, optional"},
					{Label: "Embedding model UUID", Placeholder: "from the Models pane"},
					{Label: "Size", Placeholder: "OpenSearch plan, optional"},
					{Label: "Reranking model", Placeholder: "optional; naming one enables reranking"},
					{Label: "Tags", Placeholder: "CSV, optional"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Create knowledge base " + in.get("Name") + "?\nIt provisions an OpenSearch index, which is billed."
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					kb, err := c.gradient.CreateKnowledgeBase(ctx, gradient.CreateKnowledgeBaseReq{
						Name:               in.get("Name"),
						Region:             in.get("Region"),
						ProjectID:          in.get("Project ID"),
						DatabaseID:         in.get("Database ID"),
						EmbeddingModelUUID: in.get("Embedding model UUID"),
						Size:               in.get("Size"),
						RerankingModel:     in.get("Reranking model"),
						Tags:               in.list("Tags"),
					})
					if err != nil {
						return "", err
					}
					return "Created knowledge base " + kb.Name, nil
				},
			},
			{
				Key: "e", Name: "Rename", NeedsSel: true,
				Form:    []fieldSpec{{Label: "Name", Default: func(sel paneItem) string { return sel.Name }}},
				Confirm: func(sel paneItem, in formValues) string { return "Rename to " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					return "Renamed", c.gradient.UpdateKnowledgeBase(ctx, sel.ID, map[string]any{"name": in.get("Name")})
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete knowledge base " + sel.Name + "?\nIts index and data sources go with it."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteKnowledgeBase(ctx, sel.ID)
				},
			},
			{
				Key: "I", Name: "Index now", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Start an indexing job for " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					job, err := c.gradient.StartIndexingJob(ctx, sel.ID, nil)
					if err != nil {
						return "", err
					}
					return "Indexing job " + job.UUID + " started", nil
				},
			},
			{
				Key: "S", Name: "Schedule", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Cron expression", Placeholder: "0 3 * * * — blank shows the current schedule"},
					{Label: "Data source UUIDs", Placeholder: "CSV, optional"},
				},
				// Reading the current schedule needs no confirmation; setting
				// one does.
				Confirm: func(sel paneItem, in formValues) string {
					if in.get("Cron expression") == "" {
						return ""
					}
					return "Index " + sel.Name + " on schedule " + in.get("Cron expression") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					if in.get("Cron expression") == "" {
						sched, err := c.gradient.GetScheduledIndexing(ctx, sel.ID)
						if err != nil {
							return "", err
						}
						return "schedule: " + strings.ReplaceAll(strings.TrimSpace(kvLines(sched)), "\n", "  "), nil
					}
					if _, err := c.gradient.CreateScheduledIndexing(ctx, gradient.ScheduledIndexingReq{
						KnowledgeBaseUUID: sel.ID,
						CronExpression:    in.get("Cron expression"),
						DataSourceUUIDs:   in.list("Data source UUIDs"),
					}); err != nil {
						return "", err
					}
					return "Schedule created", nil
				},
			},
			{
				Key: "U", Name: "Upload files", NeedsSel: true,
				Form: []fieldSpec{{Label: "Local paths", Placeholder: "CSV of files to upload and index"}},
				Confirm: func(sel paneItem, in formValues) string {
					return "Upload " + in.get("Local paths") + " into " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					rows, err := c.gradient.UploadKnowledgeBaseFiles(ctx, sel.ID, in.list("Local paths"))
					if err != nil {
						return "", err
					}
					return fmt.Sprintf("Uploaded %d file(s) as data sources", len(rows)), nil
				},
			},
			{
				Key: "J", Name: "Jobs", NeedsSel: true, ReadOnly: true,
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					jobs, err := c.gradient.ListKnowledgeBaseIndexingJobs(ctx, sel.ID)
					if err != nil {
						return "", err
					}
					return fmt.Sprintf("%d indexing job(s) — see the Indexing jobs pane for detail", len(jobs)), nil
				},
			},
		},
	}
}

func dataSourcePane() pane {
	return pane{
		ID:       "datasources",
		Title:    "Data sources",
		Requires: "gradient",
		Columns: []table.Column{
			col("Kind", 14), col("Location", 44), col("Chunking", 16),
			col("Last index", 14), col("Created", 22),
		},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.ListDataSources(ctx, parent.field("kb"))
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Kind, r.Location, r.ChunkingAlgorithm,
					r.LastIndexingJobStatus, r.CreatedAt))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Kind + " " + r.Location,
					Fields: map[string]string{"kb": parent.field("kb"), "kb_name": parent.field("kb_name")}})
			}
			d.Note = "sources feeding " + parent.field("kb_name")
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Add source",
				Form: []fieldSpec{
					{Label: "Kind", Placeholder: "spaces | aws | web | dropbox | upload"},
					{Label: "Bucket or URL", Placeholder: "bucket name, base URL, folder, or local path"},
					{Label: "Item path", Placeholder: "prefix inside the bucket (spaces/aws)"},
					{Label: "Region", Placeholder: "bucket region (spaces/aws)"},
					{Label: "Key ID", Placeholder: "aws only"},
					{Label: "Secret key", Placeholder: "aws only"},
					{Label: "Crawling option", Placeholder: "web: SCOPED | PATH | DOMAIN | SUBDOMAINS"},
					{Label: "Refresh token", Placeholder: "dropbox only"},
					{Label: "Chunking algorithm", Placeholder: "optional"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Add " + in.get("Kind") + " data source " + in.get("Bucket or URL") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					kb := sel.field("kb")
					req := gradient.AddDataSourceReq{ChunkingAlgorithm: in.get("Chunking algorithm")}
					switch strings.ToLower(in.get("Kind")) {
					case "spaces":
						req.SpacesDataSource = gradient.SpacesSource(in.get("Bucket or URL"), in.get("Item path"), in.get("Region"))
					case "aws", "aws-s3", "s3":
						req.AWSDataSource = gradient.AWSSource(in.get("Bucket or URL"), in.get("Item path"),
							in.get("Region"), in.get("Key ID"), in.get("Secret key"))
					case "web", "web-crawler", "crawler":
						req.WebCrawlerDataSource = gradient.WebCrawlerSource(in.get("Bucket or URL"), in.get("Crawling option"), nil)
					case "dropbox":
						req.DropboxDataSource = gradient.DropboxSource(in.get("Bucket or URL"), in.get("Refresh token"))
					case "upload", "file", "file-upload":
						// A local path is uploaded and registered in one step.
						rows, err := c.gradient.UploadKnowledgeBaseFiles(ctx, kb, []string{in.get("Bucket or URL")})
						if err != nil {
							return "", err
						}
						return fmt.Sprintf("Uploaded %d file(s)", len(rows)), nil
					default:
						return "", fmt.Errorf("unknown data source kind: %s", in.get("Kind"))
					}
					ds, err := c.gradient.AddDataSource(ctx, kb, req)
					if err != nil {
						return "", err
					}
					return "Added " + ds.Kind + " source", nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete data source " + sel.Name + "?\nIts indexed content is dropped from the knowledge base."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted", c.gradient.DeleteDataSource(ctx, sel.field("kb"), sel.ID)
				},
			},
			{
				// A Dropbox data source needs a refresh token, and the only
				// way to get one is the OAuth round trip. Run with no code to
				// get the URL, then again with the code it hands back.
				Key: "O", Name: "Dropbox auth", ReadOnly: true,
				Form: []fieldSpec{
					{Label: "Redirect URL", Placeholder: "http://localhost:8080/callback"},
					{Label: "Code", Placeholder: "blank = print the authorisation URL"},
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					redirect := in.get("Redirect URL")
					if code := in.get("Code"); code != "" {
						out, err := c.gradient.CreateDropboxTokens(ctx, code, redirect)
						if err != nil {
							return "", err
						}
						return "tokens: " + strings.ReplaceAll(strings.TrimSpace(kvLines(out)), "\n", "  "), nil
					}
					out, err := c.gradient.GetOAuthURL(ctx, "dropbox", redirect)
					if err != nil {
						return "", err
					}
					return "open: " + strings.ReplaceAll(strings.TrimSpace(kvLines(out)), "\n", "  "), nil
				},
			},
			{
				Key: "I", Name: "Index this source", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Start an indexing job for " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					job, err := c.gradient.StartIndexingJob(ctx, sel.field("kb"), []string{sel.ID})
					if err != nil {
						return "", err
					}
					return "Indexing job " + job.UUID + " started", nil
				},
			},
		},
	}
}

func indexingJobPane() pane {
	return pane{
		ID:       "indexingjobs",
		Title:    "Indexing jobs",
		Group:    "Gradient AI",
		Hotkey:   "j",
		Requires: "gradient",
		Columns: []table.Column{
			col("Status", 16), col("Phase", 18), col("Sources", 9),
			col("Tokens", 10), col("Started", 22), col("Finished", 22),
		},
		Child: "indexingjobsources",
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListIndexingJobs(ctx)
			if err != nil {
				return paneData{}, err
			}
			return indexingJobData(rows), nil
		},
		Actions: []actionSpec{
			{
				Key: "x", Name: "Cancel", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Cancel indexing job " + shorten(sel.ID, 16) + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Cancelled", c.gradient.CancelIndexingJob(ctx, sel.ID)
				},
			},
			{
				Key: "R", Name: "Report URL", NeedsSel: true, ReadOnly: true,
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					out, err := c.gradient.GetIndexingJobDetailsURL(ctx, sel.ID)
					if err != nil {
						return "", err
					}
					return strings.ReplaceAll(strings.TrimSpace(kvLines(out)), "\n", "  "), nil
				},
			},
		},
	}
}

// kbIndexingJobPane is the same listing scoped to one knowledge base.
func kbIndexingJobPane() pane {
	p := indexingJobPane()
	p.ID = "kbindexingjobs"
	p.Group = ""
	p.Hotkey = ""
	p.Load = func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
		rows, err := c.gradient.ListKnowledgeBaseIndexingJobs(ctx, parent.field("kb"))
		if err != nil {
			return paneData{}, err
		}
		d := indexingJobData(rows)
		d.Note = "indexing jobs for " + parent.field("kb_name")
		return d, nil
	}
	return p
}

func indexingJobData(rows []gradient.IndexingJobRow) paneData {
	var d paneData
	for _, r := range rows {
		d.Rows = append(d.Rows, row(r.Status, r.Phase,
			fmt.Sprintf("%d/%d", r.CompletedDatasources, r.TotalDatasources),
			itoa(r.Tokens), r.StartedAt, r.FinishedAt))
		d.Items = append(d.Items, paneItem{ID: r.UUID, Name: shorten(r.UUID, 16),
			Fields: map[string]string{"job": r.UUID, "kb": r.KnowledgeBaseUUID}})
	}
	return d
}

func indexingJobSourcePane() pane {
	return pane{
		ID:       "indexingjobsources",
		Title:    "Per-source progress",
		Requires: "gradient",
		Columns: []table.Column{
			col("Source", 38), col("Status", 14), col("Files", 12),
			col("Failed", 8), col("Skipped", 8), col("Bytes indexed", 16),
		},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.ListIndexingJobDataSources(ctx, parent.field("job"))
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(shorten(r.UUID, 38), r.Status,
					fmt.Sprintf("%d/%d", r.IndexedFileCount, r.TotalFileCount),
					itoa(r.FailedItemCount), itoa(r.SkippedItemCount),
					fmt.Sprintf("%s/%s", r.TotalBytesIndexed, r.TotalBytes)))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.UUID,
					Detail: fmt.Sprintf("Data source: %s\nStatus: %s\nStarted: %s\nCompleted: %s\nIndexed files: %d of %d\nFailed: %d\nSkipped: %d\nRemoved: %d\nBytes: %s of %s\nError: %s",
						r.UUID, r.Status, r.StartedAt, r.CompletedAt, r.IndexedFileCount, r.TotalFileCount,
						r.FailedItemCount, r.SkippedItemCount, r.RemovedItemCount,
						r.TotalBytesIndexed, r.TotalBytes, orDash(r.ErrorMsg))})
			}
			d.Note = "job " + shorten(parent.field("job"), 20)
			return d, nil
		},
	}
}
