package inference

import (
	"context"
	"fmt"
	"strings"
)

type EmbedOptions struct {
	Model          string
	Input          []string
	EncodingFormat string
	User           string
}

// EmbedVector is one row of the response, in input order.
type EmbedVector struct {
	Index      int
	Dimensions int
	Embedding  []float64
}

type EmbedResult struct {
	Model   string
	Usage   *Usage
	Vectors []EmbedVector
}

func (c *Client) Embed(ctx context.Context, o EmbedOptions) (*EmbedResult, error) {
	nonEmpty := false
	for _, s := range o.Input {
		if strings.TrimSpace(s) != "" {
			nonEmpty = true
			break
		}
	}
	if !nonEmpty {
		return nil, fmt.Errorf("input is required")
	}
	model := o.Model
	if model == "" {
		model = DefaultEmbedModel
	}
	b := body{"model": model, "input": o.Input}.
		set("encoding_format", o.EncodingFormat).
		set("user", o.User)

	var raw struct {
		Model string `json:"model"`
		Usage *Usage `json:"usage"`
		Data  []struct {
			Index     int       `json:"index"`
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
	}
	if err := c.post(ctx, target{}, "/embeddings", b, &raw); err != nil {
		return nil, err
	}
	res := &EmbedResult{Model: raw.Model, Usage: raw.Usage}
	for _, d := range raw.Data {
		res.Vectors = append(res.Vectors, EmbedVector{
			Index:      d.Index,
			Dimensions: len(d.Embedding),
			Embedding:  d.Embedding,
		})
	}
	return res, nil
}
