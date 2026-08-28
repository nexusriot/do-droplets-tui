package spaces

import (
	"context"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// S3 caps a single delete request at 1000 keys.
const deleteBatchSize = 1000

// FolderRow is one "directory" at the current level. A folder in S3 is just a
// shared key prefix — and, when created explicitly, a zero-byte object whose
// key ends in '/'.
type FolderRow struct {
	Key  string // full prefix, trailing slash included
	Name string // the segment below the listing prefix
}

// ListLevel lists one directory level: the objects directly under prefix plus
// the sub-prefixes beside them. It follows continuation tokens so the caller
// sees the whole level.
func (c *Client) ListLevel(ctx context.Context, bucket, prefix string) ([]FolderRow, []ObjectRow, error) {
	bucket = strings.TrimSpace(bucket)
	if bucket == "" {
		return nil, nil, fmt.Errorf("bucket name is required")
	}

	var (
		folders []FolderRow
		objects []ObjectRow
	)
	paginator := s3.NewListObjectsV2Paginator(c.s3, &s3.ListObjectsV2Input{
		Bucket:    aws.String(bucket),
		Prefix:    aws.String(prefix),
		Delimiter: aws.String("/"),
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, obj := range page.Contents {
			key := aws.ToString(obj.Key)
			if key == prefix {
				continue // the folder marker itself
			}
			row := ObjectRow{
				Key:          key,
				Name:         strings.TrimPrefix(key, prefix),
				Size:         aws.ToInt64(obj.Size),
				StorageClass: string(obj.StorageClass),
			}
			if obj.LastModified != nil {
				row.LastModified = *obj.LastModified
			}
			if obj.ETag != nil {
				row.ETag = strings.Trim(*obj.ETag, `"`)
			}
			objects = append(objects, row)
		}
		for _, cp := range page.CommonPrefixes {
			p := aws.ToString(cp.Prefix)
			folders = append(folders, FolderRow{
				Key:  p,
				Name: strings.TrimSuffix(strings.TrimPrefix(p, prefix), "/"),
			})
		}
	}
	return folders, objects, nil
}

// CreateFolder writes the zero-byte marker object that makes an empty folder
// visible.
func (c *Client) CreateFolder(ctx context.Context, bucket, prefix string) (string, error) {
	bucket = strings.TrimSpace(bucket)
	prefix = strings.TrimSpace(prefix)
	if bucket == "" {
		return "", fmt.Errorf("bucket name is required")
	}
	if prefix == "" {
		return "", fmt.Errorf("folder name is required")
	}
	key := prefix
	if !strings.HasSuffix(key, "/") {
		key += "/"
	}
	_, err := c.s3.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   strings.NewReader(""),
	})
	if err != nil {
		return "", err
	}
	return key, nil
}

// UploadFile puts a local file at `key`. An empty key derives one from the
// file's base name under `prefix`.
func (c *Client) UploadFile(ctx context.Context, bucket, key, filePath string) (int64, error) {
	bucket = strings.TrimSpace(bucket)
	if bucket == "" {
		return 0, fmt.Errorf("bucket name is required")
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
	if info.IsDir() {
		return 0, fmt.Errorf("%s is a directory", filePath)
	}
	if strings.TrimSpace(key) == "" {
		key = filepath.Base(filePath)
	}
	_, err = c.s3.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(bucket),
		Key:           aws.String(key),
		Body:          f,
		ContentLength: aws.Int64(info.Size()),
		ContentType:   aws.String(GuessContentType(filePath)),
	})
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// DownloadFile writes an object to a local path. An empty destPath saves into
// the working directory under the object's base name.
func (c *Client) DownloadFile(ctx context.Context, bucket, key, destPath string) (string, int64, error) {
	bucket = strings.TrimSpace(bucket)
	key = strings.TrimSpace(key)
	if bucket == "" || key == "" {
		return "", 0, fmt.Errorf("bucket and key are required")
	}
	if strings.TrimSpace(destPath) == "" {
		destPath = filepath.Base(strings.TrimSuffix(key, "/"))
	}
	// A directory destination keeps the object's own name.
	if info, err := os.Stat(destPath); err == nil && info.IsDir() {
		destPath = filepath.Join(destPath, filepath.Base(strings.TrimSuffix(key, "/")))
	}

	out, err := c.s3.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return "", 0, err
	}
	defer out.Body.Close()

	f, err := os.OpenFile(destPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	n, err := io.Copy(f, out.Body)
	if err != nil {
		return "", 0, err
	}
	return destPath, n, nil
}

// GuessContentType maps a file extension to a MIME type, falling back to the
// generic binary type so an upload always declares something.
func GuessContentType(filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	if ct, ok := extraContentTypes[ext]; ok {
		return ct
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

// Types the system mime table usually misses on a minimal container.
var extraContentTypes = map[string]string{
	".md":    "text/markdown",
	".jsonl": "application/jsonl",
	".deb":   "application/vnd.debian.binary-package",
	".iso":   "application/x-iso9660-image",
	".tar":   "application/x-tar",
	".gz":    "application/gzip",
}
