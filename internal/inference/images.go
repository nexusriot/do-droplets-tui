package inference

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

type ImageOptions struct {
	Model             string
	Prompt            string
	N                 *int
	Background        string
	Moderation        string
	OutputCompression *int
	OutputFormat      string
	PartialImages     *int
	Quality           string
	Size              string
	User              string
}

type GeneratedImage struct {
	B64           string
	URL           string
	RevisedPrompt string
}

type ImageResult struct {
	Created int64
	Usage   *Usage
	// Format is what the bytes are actually in, so a save picks the right
	// suffix.
	Format string
	Images []GeneratedImage
}

func (c *Client) GenerateImages(ctx context.Context, o ImageOptions) (*ImageResult, error) {
	if strings.TrimSpace(o.Prompt) == "" {
		return nil, fmt.Errorf("prompt is required")
	}
	model := o.Model
	if model == "" {
		model = DefaultImageModel
	}
	n := 1
	if o.N != nil && *o.N > 0 {
		n = *o.N
	}
	b := body{"model": model, "prompt": o.Prompt, "n": n}.
		set("background", o.Background).
		set("moderation", o.Moderation).
		set("output_compression", o.OutputCompression).
		set("output_format", o.OutputFormat).
		set("partial_images", o.PartialImages).
		set("quality", o.Quality).
		set("size", o.Size).
		set("user", o.User)

	var raw struct {
		Created int64  `json:"created"`
		Usage   *Usage `json:"usage"`
		Data    []struct {
			B64JSON       string `json:"b64_json"`
			URL           string `json:"url"`
			RevisedPrompt string `json:"revised_prompt"`
		} `json:"data"`
	}
	if err := c.post(ctx, target{}, "/images/generations", b, &raw); err != nil {
		return nil, err
	}
	format := strings.ToLower(strings.TrimSpace(o.OutputFormat))
	if format == "" {
		format = "png"
	}
	res := &ImageResult{Created: raw.Created, Usage: raw.Usage, Format: format}
	for _, d := range raw.Data {
		res.Images = append(res.Images, GeneratedImage{
			B64:           d.B64JSON,
			URL:           d.URL,
			RevisedPrompt: d.RevisedPrompt,
		})
	}
	return res, nil
}

// SaveImages writes generated images to disk. b64 is the usual shape; a URL is
// fetched. pathFor picks the destination for image i.
func (c *Client) SaveImages(ctx context.Context, images []GeneratedImage, pathFor func(i int) string) ([]string, error) {
	var written []string
	for i, img := range images {
		dest := pathFor(i)
		switch {
		case img.B64 != "":
			data, err := base64.StdEncoding.DecodeString(img.B64)
			if err != nil {
				return written, fmt.Errorf("decoding image %d: %w", i+1, err)
			}
			if err := os.WriteFile(dest, data, 0o600); err != nil {
				return written, err
			}
		case img.URL != "":
			data, err := c.fetch(ctx, img.URL)
			if err != nil {
				return written, fmt.Errorf("downloading image %d: %w", i+1, err)
			}
			if err := os.WriteFile(dest, data, 0o600); err != nil {
				return written, err
			}
		default:
			continue
		}
		written = append(written, dest)
	}
	return written, nil
}

func (c *Client) fetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}
