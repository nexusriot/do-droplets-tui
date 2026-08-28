package inference

import (
	"context"
	"fmt"
	"strings"
)

// Async invoke drives the fal models (image / audio / speech), which run long
// enough that the API returns a job rather than a result.

type InvocationTag struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type AsyncInvokeOptions struct {
	// ModelID goes out as `model_id` — `model` is silently ignored by the API,
	// which then rejects the request for having no model at all.
	ModelID string
	Input   map[string]any
	Tags    []InvocationTag
}

func (c *Client) AsyncInvoke(ctx context.Context, o AsyncInvokeOptions) (map[string]any, error) {
	id := strings.TrimSpace(o.ModelID)
	if id == "" {
		return nil, fmt.Errorf("model is required")
	}
	input := o.Input
	if input == nil {
		input = map[string]any{}
	}
	b := body{"model_id": id, "input": input}
	if tags := cleanTags(o.Tags); len(tags) > 0 {
		b["tags"] = tags
	}
	var out map[string]any
	err := c.post(ctx, target{}, "/async-invoke", b, &out)
	return out, err
}

func cleanTags(tags []InvocationTag) []InvocationTag {
	out := make([]InvocationTag, 0, len(tags))
	for _, t := range tags {
		if key := strings.TrimSpace(t.Key); key != "" {
			out = append(out, InvocationTag{Key: key, Value: t.Value})
		}
	}
	return out
}

// ParseTagCSV reads "key=value,other=thing" into invocation tags.
func ParseTagCSV(csv string) []InvocationTag {
	var out []InvocationTag
	for _, part := range strings.Split(csv, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key, value, _ := strings.Cut(part, "=")
		if key = strings.TrimSpace(key); key == "" {
			continue
		}
		out = append(out, InvocationTag{Key: key, Value: strings.TrimSpace(value)})
	}
	return out
}
