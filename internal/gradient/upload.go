package gradient

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// File uploads happen in two hops: the control plane hands out a short-lived
// presigned PUT URL, and the bytes go straight to object storage without a
// bearer token. Only the second hop needs a plain HTTP client.

var uploadClient = &http.Client{Timeout: 10 * time.Minute}

// PutPresigned uploads one local file to a presigned URL and returns the byte
// count written.
func PutPresigned(ctx context.Context, presignedURL, filePath string) (int64, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, presignedURL, f)
	if err != nil {
		return 0, err
	}
	req.ContentLength = info.Size()
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := uploadClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return 0, fmt.Errorf("upload failed: HTTP %d", resp.StatusCode)
	}
	return info.Size(), nil
}

// UploadedFile is one file that made it to object storage and is ready to be
// referenced as a data source.
type UploadedFile struct {
	Name      string
	ObjectKey string
	Size      int64
}

// UploadKnowledgeBaseFiles runs the whole upload dance for a knowledge base:
// declare the files, PUT each one, then register each as a file-upload data
// source. It returns the data sources it created.
func (c *Client) UploadKnowledgeBaseFiles(ctx context.Context, kbUUID string, paths []string) ([]DataSourceRow, error) {
	uploaded, err := c.uploadAll(ctx, paths, c.CreateDataSourcePresignedURLs)
	if err != nil {
		return nil, err
	}
	rows := make([]DataSourceRow, 0, len(uploaded))
	for _, u := range uploaded {
		row, err := c.AddDataSource(ctx, kbUUID, AddDataSourceReq{
			FileUploadDataSource: FileUploadSource(u.Name, u.ObjectKey, strconv.FormatInt(u.Size, 10)),
		})
		if err != nil {
			return rows, err
		}
		if row != nil {
			rows = append(rows, *row)
		}
	}
	return rows, nil
}

// UploadEvaluationDataset uploads one .jsonl and registers it as a dataset.
// `kind` selects the presign endpoint: "agent" for agent evaluations,
// "model" for model evaluations, which use different buckets.
func (c *Client) UploadEvaluationDataset(ctx context.Context, kind, name, path string) (map[string]any, error) {
	presign := c.CreateEvaluationDatasetPresignedURLs
	if kind == "model" {
		presign = c.CreateModelEvaluationDatasetPresignedURLs
	}
	uploaded, err := c.uploadAll(ctx, []string{path}, presign)
	if err != nil {
		return nil, err
	}
	if len(uploaded) == 0 {
		return nil, fmt.Errorf("no file was uploaded")
	}
	u := uploaded[0]
	datasetName := trim(name)
	if datasetName == "" {
		datasetName = u.Name
	}
	return c.CreateEvaluationDataset(ctx, datasetName, map[string]any{
		"original_file_name": u.Name,
		"stored_object_key":  u.ObjectKey,
		"size_in_bytes":      strconv.FormatInt(u.Size, 10),
	})
}

func (c *Client) uploadAll(ctx context.Context, paths []string, presign func(context.Context, []UploadFileSpec) ([]PresignedUpload, error)) ([]UploadedFile, error) {
	if len(paths) == 0 {
		return nil, errRequired("at least one file")
	}
	specs := make([]UploadFileSpec, 0, len(paths))
	sizes := make(map[string]int64, len(paths))
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		name := filepath.Base(p)
		sizes[name] = info.Size()
		specs = append(specs, UploadFileSpec{
			OriginalFileName: name,
			FileSize:         strconv.FormatInt(info.Size(), 10),
		})
	}

	slots, err := presign(ctx, specs)
	if err != nil {
		return nil, err
	}
	// Match slots back to local paths by file name; the API echoes it back.
	byName := make(map[string]string, len(paths))
	for _, p := range paths {
		byName[filepath.Base(p)] = p
	}

	out := make([]UploadedFile, 0, len(slots))
	for i, slot := range slots {
		name := slot.OriginalFileName
		if name == "" && i < len(specs) {
			name = specs[i].OriginalFileName
		}
		local, ok := byName[name]
		if !ok {
			return out, fmt.Errorf("presigned slot for unknown file %q", name)
		}
		size, err := PutPresigned(ctx, slot.PresignedURL, local)
		if err != nil {
			return out, err
		}
		out = append(out, UploadedFile{Name: name, ObjectKey: slot.ObjectKey, Size: size})
	}
	return out, nil
}
