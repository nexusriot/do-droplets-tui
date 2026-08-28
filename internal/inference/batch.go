package inference

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Batch inference runs a whole .jsonl of requests offline. Submitting one is
// three hops: declare the file, PUT it to the presigned URL, create the job.

type BatchRow struct {
	BatchID          string
	Status           string
	Provider         string
	Endpoint         string
	FileID           string
	CompletionWindow string
	Total            int
	Completed        int
	Failed           int
	CreatedAt        string
	CompletedAt      string
	ExpiresAt        string
	Raw              map[string]any
}

type batchWire struct {
	BatchID       string `json:"batch_id"`
	ID            string `json:"id"`
	Status        string `json:"status"`
	Provider      string `json:"provider"`
	Endpoint      string `json:"endpoint"`
	FileID        string `json:"file_id"`
	Window        string `json:"completion_window"`
	RequestCounts struct {
		Total     int `json:"total"`
		Completed int `json:"completed"`
		Failed    int `json:"failed"`
	} `json:"request_counts"`
	CreatedAt   any    `json:"created_at"`
	CompletedAt any    `json:"completed_at"`
	ExpiresAt   any    `json:"expires_at"`
	Raw         string `json:"-"`
}

func (w batchWire) row() BatchRow {
	id := w.BatchID
	if id == "" {
		id = w.ID
	}
	return BatchRow{
		BatchID:          id,
		Status:           w.Status,
		Provider:         w.Provider,
		Endpoint:         w.Endpoint,
		FileID:           w.FileID,
		CompletionWindow: w.Window,
		Total:            w.RequestCounts.Total,
		Completed:        w.RequestCounts.Completed,
		Failed:           w.RequestCounts.Failed,
		CreatedAt:        stringify(w.CreatedAt),
		CompletedAt:      stringify(w.CompletedAt),
		ExpiresAt:        stringify(w.ExpiresAt),
	}
}

// The API reports timestamps as either an epoch number or an ISO string.
func stringify(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return fmt.Sprintf("%.0f", t)
	case nil:
		return ""
	default:
		return fmt.Sprint(t)
	}
}

// BatchFile is the presigned slot returned when a batch input file is declared.
type BatchFile struct {
	FileID    string `json:"file_id"`
	UploadURL string `json:"upload_url"`
	ExpiresAt string `json:"expires_at"`
}

// CreateBatchFile declares the input file and gets a short-lived presigned PUT
// URL for it.
func (c *Client) CreateBatchFile(ctx context.Context, fileName string) (*BatchFile, error) {
	name := strings.TrimSpace(fileName)
	if !strings.HasSuffix(strings.ToLower(name), ".jsonl") {
		return nil, fmt.Errorf("the batch input file must end in .jsonl")
	}
	var out BatchFile
	if err := c.post(ctx, target{}, "/batches/files", map[string]any{"file_name": name}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UploadBatchFile PUTs the file to the presigned URL. It is presigned, so it
// carries no bearer token of its own.
func (c *Client) UploadBatchFile(ctx context.Context, uploadURL, filePath string) (int64, error) {
	if strings.TrimSpace(uploadURL) == "" {
		return 0, fmt.Errorf("upload URL is required")
	}
	f, err := os.Open(filePath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, f)
	if err != nil {
		return 0, err
	}
	req.ContentLength = info.Size()
	req.Header.Set("Content-Type", "application/jsonl")

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return 0, fmt.Errorf("upload failed: HTTP %d", resp.StatusCode)
	}
	return info.Size(), nil
}

type CreateBatchOptions struct {
	FileID   string
	Provider string // openai | anthropic
	Endpoint string // required for openai, must be absent for anthropic
	Window   string
	// RequestID is an idempotency key, so a retry returns the existing job
	// rather than duplicating it.
	RequestID string
	Metadata  map[string]any
}

func (c *Client) CreateBatch(ctx context.Context, o CreateBatchOptions) (*BatchRow, error) {
	if strings.TrimSpace(o.FileID) == "" {
		return nil, fmt.Errorf("file_id is required")
	}
	provider := strings.TrimSpace(o.Provider)
	if provider == "" {
		provider = "openai"
	}
	requestID := strings.TrimSpace(o.RequestID)
	if requestID == "" {
		return nil, fmt.Errorf("request_id is required (it is the idempotency key)")
	}
	window := strings.TrimSpace(o.Window)
	if window == "" {
		window = "24h"
	}
	b := body{
		"file_id":           strings.TrimSpace(o.FileID),
		"provider":          provider,
		"completion_window": window,
		"request_id":        requestID,
	}.set("metadata", o.Metadata)
	if provider == "openai" {
		endpoint := strings.TrimSpace(o.Endpoint)
		if endpoint == "" {
			endpoint = "/v1/chat/completions"
		}
		b["endpoint"] = endpoint
	}
	var w batchWire
	if err := c.post(ctx, target{}, "/batches", b, &w); err != nil {
		return nil, err
	}
	row := w.row()
	return &row, nil
}

// SubmitBatch runs all three hops for a local .jsonl in one call.
func (c *Client) SubmitBatch(ctx context.Context, filePath string, o CreateBatchOptions) (*BatchRow, error) {
	file, err := c.CreateBatchFile(ctx, filepath.Base(filePath))
	if err != nil {
		return nil, err
	}
	if _, err := c.UploadBatchFile(ctx, file.UploadURL, filePath); err != nil {
		return nil, err
	}
	o.FileID = file.FileID
	return c.CreateBatch(ctx, o)
}

func (c *Client) ListBatches(ctx context.Context) ([]BatchRow, error) {
	var raw struct {
		Batches []batchWire `json:"batches"`
		Data    []batchWire `json:"data"`
	}
	if err := c.get(ctx, target{}, "/batches", &raw); err != nil {
		return nil, err
	}
	wires := raw.Batches
	if len(wires) == 0 {
		wires = raw.Data
	}
	out := make([]BatchRow, 0, len(wires))
	for _, w := range wires {
		out = append(out, w.row())
	}
	return out, nil
}

func (c *Client) GetBatch(ctx context.Context, batchID string) (*BatchRow, error) {
	var w batchWire
	if err := c.get(ctx, target{}, "/batches/"+url.PathEscape(batchID), &w); err != nil {
		return nil, err
	}
	row := w.row()
	return &row, nil
}

// BatchResults points at the finished output and error files.
type BatchResults struct {
	OutputFileURL string `json:"output_file_url"`
	ErrorFileURL  string `json:"error_file_url"`
	Status        string `json:"status"`
}

func (c *Client) GetBatchResults(ctx context.Context, batchID string) (*BatchResults, error) {
	var out BatchResults
	if err := c.get(ctx, target{}, "/batches/"+url.PathEscape(batchID)+"/results", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CancelBatch(ctx context.Context, batchID string) error {
	return c.post(ctx, target{}, "/batches/"+url.PathEscape(batchID)+"/cancel", map[string]any{}, nil)
}

// DownloadBatchFile saves a results or errors file to disk. The URLs are
// presigned, so no bearer token goes with the request.
func (c *Client) DownloadBatchFile(ctx context.Context, fileURL, destPath string) (int, error) {
	data, err := c.fetch(ctx, fileURL)
	if err != nil {
		return 0, err
	}
	if err := os.WriteFile(destPath, data, 0o600); err != nil {
		return 0, err
	}
	return len(data), nil
}
