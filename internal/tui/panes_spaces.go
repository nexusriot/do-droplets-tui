package tui

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
)

// The Spaces object browser. Spaces is S3-compatible and lives outside the
// control plane, so it needs its own credentials; without them the pane says
// so instead of failing every call.

func init() {
	registerPanes(spacesBucketPane(), spacesObjectPane())
}

const paneSpacesBuckets = "spacesbuckets"

func spacesBucketPane() pane {
	return pane{
		ID:       paneSpacesBuckets,
		Title:    "Spaces buckets",
		Group:    "Infrastructure",
		Hotkey:   "u",
		Requires: "spaces",
		Columns:  []table.Column{col("Bucket", 44), col("Created", 24)},
		Child:    "spacesobjects",
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.spaces.ListBuckets(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.Created.Format(time.DateTime)))
				d.Items = append(d.Items, paneItem{ID: r.Name, Name: r.Name,
					Fields: map[string]string{"bucket": r.Name, "prefix": ""}})
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create bucket",
				Form:    []fieldSpec{{Label: "Name", Placeholder: "my-bucket"}},
				Confirm: func(_ paneItem, in formValues) string { return "Create bucket " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					name := in.get("Name")
					return "Created bucket " + name, c.spaces.CreateBucket(ctx, name)
				},
			},
			{
				Key: "d", Name: "Delete bucket", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete bucket " + sel.Name + "?\nIt must already be empty."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted bucket " + sel.Name, c.spaces.DeleteBucket(ctx, sel.ID)
				},
			},
		},
	}
}

// spacesObjectPane lists one directory level of a bucket. Drilling into a
// folder re-enters this same pane with a deeper prefix, which is why it is
// its own child.
func spacesObjectPane() pane {
	return pane{
		ID:       "spacesobjects",
		Title:    "Objects",
		Requires: "spaces",
		Columns:  []table.Column{col("Key", 46), col("Size", 12), col("Modified", 22), col("Class", 10)},
		ChildFunc: func(sel paneItem) string {
			// Only folders drill further; files fall through to the detail view.
			if sel.field("kind") == "folder" {
				return "spacesobjects"
			}
			return ""
		},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			bucket := parent.field("bucket")
			prefix := parent.field("prefix")
			if bucket == "" {
				return paneData{}, fmt.Errorf("no bucket in scope")
			}
			folders, objects, err := c.spaces.ListLevel(ctx, bucket, prefix)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, f := range folders {
				d.Rows = append(d.Rows, row(f.Name+"/", "", "", "dir"))
				d.Items = append(d.Items, paneItem{ID: f.Key, Name: f.Name,
					Fields: map[string]string{"bucket": bucket, "prefix": f.Key, "kind": "folder"}})
			}
			for _, o := range objects {
				name := o.Name
				if name == "" {
					name = o.Key
				}
				d.Rows = append(d.Rows, row(name, humanBytes(o.Size),
					o.LastModified.Format(time.DateTime), o.StorageClass))
				d.Items = append(d.Items, paneItem{ID: o.Key, Name: name,
					Fields: map[string]string{"bucket": bucket, "prefix": prefix, "kind": "object"},
					Detail: fmt.Sprintf("Key: %s\nSize: %s (%d bytes)\nModified: %s\nStorage class: %s\nETag: %s",
						o.Key, humanBytes(o.Size), o.Size, o.LastModified.Format(time.RFC3339),
						orDash(o.StorageClass), orDash(o.ETag))})
			}
			d.Note = fmt.Sprintf("%s/%s — %d folder(s), %d object(s)", bucket, prefix, len(folders), len(objects))
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "F", Name: "New folder", NeedsSel: true,
				Form: []fieldSpec{{Label: "Folder name", Placeholder: "logs"}},
				Confirm: func(_ paneItem, in formValues) string {
					return "Create folder " + in.get("Folder name") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					bucket, prefix := sel.field("bucket"), listingPrefix(sel)
					key, err := c.spaces.CreateFolder(ctx, bucket, prefix+in.get("Folder name"))
					if err != nil {
						return "", err
					}
					return "Created folder " + key, nil
				},
			},
			{
				Key: "U", Name: "Upload", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Local path", Placeholder: "/home/me/backup.tar.gz"},
					{Label: "Key", Placeholder: "blank = the file's own name under this folder"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Upload " + in.get("Local path") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					bucket, prefix := sel.field("bucket"), listingPrefix(sel)
					local := in.get("Local path")
					key := in.get("Key")
					if key == "" {
						key = prefix + path.Base(local)
					}
					n, err := c.spaces.UploadFile(ctx, bucket, key, local)
					if err != nil {
						return "", err
					}
					return fmt.Sprintf("Uploaded %s (%s)", key, humanBytes(n)), nil
				},
			},
			{
				Key: "W", Name: "Download", NeedsSel: true,
				Form: []fieldSpec{{Label: "Save to", Placeholder: "blank = the object's name in the working directory"}},
				Confirm: func(sel paneItem, _ formValues) string {
					if sel.field("kind") == "folder" {
						return ""
					}
					return "Download " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					if sel.field("kind") == "folder" {
						return "", fmt.Errorf("select a file, not a folder")
					}
					dest, n, err := c.spaces.DownloadFile(ctx, sel.field("bucket"), sel.ID, in.get("Save to"))
					if err != nil {
						return "", err
					}
					return fmt.Sprintf("Saved %s (%s)", dest, humanBytes(n)), nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					if sel.field("kind") == "folder" {
						return "Delete folder " + sel.Name + "/ and everything under it?\nThis cannot be undone."
					}
					return "Delete object " + sel.Name + "?\nThis cannot be undone."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					bucket := sel.field("bucket")
					if sel.field("kind") != "folder" {
						return "Deleted " + sel.Name, c.spaces.DeleteObject(ctx, bucket, sel.ID)
					}
					// A folder is a prefix; every key beneath it has to go.
					keys, err := keysUnder(ctx, c, bucket, sel.ID)
					if err != nil {
						return "", err
					}
					if err := c.spaces.DeleteObjects(ctx, bucket, keys); err != nil {
						return "", err
					}
					return fmt.Sprintf("Deleted %d object(s) under %s", len(keys), sel.ID), nil
				},
			},
			{
				Key: "D", Name: "Delete matching", NeedsSel: true,
				Form: []fieldSpec{{Label: "Key contains", Placeholder: "substring; every match under this folder goes"}},
				Confirm: func(sel paneItem, in formValues) string {
					return "Delete every object under " + listingPrefix(sel) + " whose key contains " +
						in.get("Key contains") + "?\nThis cannot be undone."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					needle := in.get("Key contains")
					if needle == "" {
						return "", fmt.Errorf("a substring is required — refusing to delete the whole prefix")
					}
					bucket := sel.field("bucket")
					all, err := keysUnder(ctx, c, bucket, listingPrefix(sel))
					if err != nil {
						return "", err
					}
					var matched []string
					for _, k := range all {
						if strings.Contains(k, needle) {
							matched = append(matched, k)
						}
					}
					if len(matched) == 0 {
						return "Nothing matched", nil
					}
					if err := c.spaces.DeleteObjects(ctx, bucket, matched); err != nil {
						return "", err
					}
					return fmt.Sprintf("Deleted %d object(s)", len(matched)), nil
				},
			},
		},
	}
}

// listingPrefix is the prefix of the level a row is displayed in, which is
// where a new folder or upload should land.
func listingPrefix(sel paneItem) string {
	if sel.field("kind") == "folder" {
		// A folder row's own prefix is one level deeper than its listing; the
		// parent's prefix is what the level itself was loaded with.
		if p := sel.field("prefix"); strings.HasSuffix(p, "/") {
			return parentPrefix(p)
		}
	}
	return sel.field("prefix")
}

func parentPrefix(prefix string) string {
	trimmed := strings.TrimSuffix(prefix, "/")
	if i := strings.LastIndex(trimmed, "/"); i >= 0 {
		return trimmed[:i+1]
	}
	return ""
}

// keysUnder lists every object key below a prefix, descending into folders.
func keysUnder(ctx context.Context, c paneCtx, bucket, prefix string) ([]string, error) {
	var keys []string
	queue := []string{prefix}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		folders, objects, err := c.spaces.ListLevel(ctx, bucket, cur)
		if err != nil {
			return nil, err
		}
		for _, o := range objects {
			keys = append(keys, o.Key)
		}
		for _, f := range folders {
			queue = append(queue, f.Key)
		}
		// The zero-byte marker for the folder itself is filtered out of the
		// listing, so add it back or the folder lingers as an empty entry.
		if strings.HasSuffix(cur, "/") {
			keys = append(keys, cur)
		}
	}
	return keys, nil
}

func humanBytes(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
