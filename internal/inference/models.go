package inference

import (
	"context"
	"sort"
)

// Model is one entry from /v1/models.
type Model struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	OwnedBy string `json:"owned_by"`
}

func (c *Client) ListModels(ctx context.Context) ([]Model, error) {
	var raw struct {
		Data   []Model `json:"data"`
		Models []Model `json:"models"`
	}
	if err := c.get(ctx, target{}, "/models", &raw); err != nil {
		return nil, err
	}
	models := raw.Data
	if len(models) == 0 {
		models = raw.Models
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	return models, nil
}
