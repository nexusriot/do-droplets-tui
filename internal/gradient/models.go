package gradient

import (
	"context"
	"encoding/json"
	"net/url"
)

// ---- models --------------------------------------------------------------

type ListModelsOpts struct {
	Usecases   []string
	PublicOnly *bool
}

func (c *Client) ListModels(ctx context.Context, opts ListModelsOpts) ([]ModelRow, error) {
	q := url.Values{}
	for _, u := range opts.Usecases {
		q.Add("usecases", u)
	}
	if opts.PublicOnly != nil {
		if *opts.PublicOnly {
			q.Set("public_only", "true")
		} else {
			q.Set("public_only", "false")
		}
	}
	path := genAI + "/models"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	return listRows(ctx, c, path, "models", mapModel)
}

func (c *Client) ListModelCatalog(ctx context.Context) ([]ModelRow, error) {
	return listRows(ctx, c, genAI+"/models/catalog", "models", mapModel)
}

func (c *Client) GetCatalogModel(ctx context.Context, id string) (map[string]any, error) {
	return c.getLoose(ctx, genAI+"/models/catalog/"+enc(id), "model")
}

// ---- model API keys ------------------------------------------------------

func (c *Client) ListModelAPIKeys(ctx context.Context) ([]APIKeyRow, error) {
	return listRows(ctx, c, genAI+"/models/api_keys", "api_key_infos", mapAPIKey)
}

func (c *Client) CreateModelAPIKey(ctx context.Context, name string) (*APIKeyRow, error) {
	return c.agentKeyCall(ctx, "POST", genAI+"/models/api_keys", map[string]any{"name": trim(name)})
}

func (c *Client) UpdateModelAPIKey(ctx context.Context, keyUUID, name string) (*APIKeyRow, error) {
	return c.agentKeyCall(ctx, "PUT", genAI+"/models/api_keys/"+enc(keyUUID),
		map[string]any{"api_key_uuid": trim(keyUUID), "name": trim(name)})
}

func (c *Client) DeleteModelAPIKey(ctx context.Context, keyUUID string) error {
	return c.del(ctx, genAI+"/models/api_keys/"+enc(keyUUID))
}

func (c *Client) RegenerateModelAPIKey(ctx context.Context, keyUUID string) (*APIKeyRow, error) {
	return c.agentKeyCall(ctx, "PUT", genAI+"/models/api_keys/"+enc(keyUUID)+"/regenerate", nil)
}

// ---- model routers -------------------------------------------------------

type CreateRouterReq struct {
	Name           string
	Description    string
	FallbackModels []string
	Regions        []string
	Policies       []any
}

func (c *Client) ListModelRouters(ctx context.Context) ([]RouterRow, error) {
	return listRows(ctx, c, genAI+"/models/routers", "model_routers", mapRouter)
}

func (c *Client) GetModelRouter(ctx context.Context, uuid string) (map[string]any, error) {
	return c.getLoose(ctx, genAI+"/models/routers/"+enc(uuid), "model_router")
}

func (c *Client) CreateModelRouter(ctx context.Context, r CreateRouterReq) (*RouterRow, error) {
	b := body{}.
		setStr("name", r.Name).
		setStr("description", r.Description).
		setStrs("fallback_models", r.FallbackModels).
		setStrs("regions", r.Regions)
	if len(r.Policies) > 0 {
		b["policies"] = r.Policies
	}
	if _, ok := b["name"]; !ok {
		return nil, errRequired("router name")
	}
	var out struct {
		Router json.RawMessage `json:"model_router"`
	}
	if err := c.post(ctx, genAI+"/models/routers", b, &out); err != nil {
		return nil, err
	}
	row, err := mapRouter(out.Router)
	return &row, err
}

func (c *Client) UpdateModelRouter(ctx context.Context, uuid string, fields map[string]any) error {
	return c.put(ctx, genAI+"/models/routers/"+enc(uuid), fields, nil)
}

func (c *Client) DeleteModelRouter(ctx context.Context, uuid string) error {
	return c.del(ctx, genAI+"/models/routers/"+enc(uuid))
}

func (c *Client) ListRouterPresets(ctx context.Context) ([]map[string]any, error) {
	return c.listLoose(ctx, genAI+"/models/routers/presets", "presets", "router_presets")
}

func (c *Client) ListRouterTaskPresets(ctx context.Context) ([]map[string]any, error) {
	return c.listLoose(ctx, genAI+"/models/routers/tasks/presets", "presets", "task_presets")
}

// ---- custom models -------------------------------------------------------

type ImportCustomModelReq struct {
	Name               string
	Description        string
	PreferredGPURegion string
	// SourceRef names the upstream repository, e.g.
	// {"source_type": "hugging_face", "repo_id": "...", "hf_token": "..."}.
	SourceRef            any
	Tags                 []string
	AcceptTerms          *bool
	AcceptHFTokenStorage *bool
}

func (c *Client) ListCustomModels(ctx context.Context) ([]CustomModelRow, error) {
	return listRows(ctx, c, genAI+"/custom_models", "models", mapCustomModel)
}

func (c *Client) GetCustomModel(ctx context.Context, uuid string) (map[string]any, error) {
	return c.getLoose(ctx, genAI+"/custom_models/"+enc(uuid), "model")
}

// ImportCustomModel pulls a model in from Hugging Face or Spaces. Importing
// from Hugging Face stores the HF token, hence the explicit acknowledgement
// flags the API requires.
func (c *Client) ImportCustomModel(ctx context.Context, r ImportCustomModelReq) (map[string]any, error) {
	b := body{}.
		setStr("name", r.Name).
		setStr("description", r.Description).
		setStr("preferred_gpu_region", r.PreferredGPURegion).
		setAny("source_ref", r.SourceRef).
		setBool("accept_terms_and_conditions", r.AcceptTerms).
		setBool("accept_hf_token_storage", r.AcceptHFTokenStorage)
	if len(r.Tags) > 0 {
		b["tags"] = map[string]any{"tags": r.Tags}
	}
	if _, ok := b["name"]; !ok {
		return nil, errRequired("model name")
	}
	var out map[string]any
	if err := c.post(ctx, genAI+"/custom_models/import", b, &out); err != nil {
		return nil, err
	}
	return unwrap(out, "model"), nil
}

func (c *Client) UpdateCustomModelMetadata(ctx context.Context, uuid string, fields map[string]any) error {
	return c.patch(ctx, genAI+"/custom_models/"+enc(uuid)+"/metadata", fields, nil)
}

func (c *Client) DeleteCustomModel(ctx context.Context, uuid string) error {
	return c.del(ctx, genAI+"/custom_models/"+enc(uuid))
}

// ---- provider keys (Anthropic / OpenAI) ---------------------------------

func (c *Client) ListProviderKeys(ctx context.Context, provider string) ([]ProviderKeyRow, error) {
	seg, err := providerSeg(provider)
	if err != nil {
		return nil, err
	}
	return listRows(ctx, c, genAI+"/"+seg+"/keys", "api_key_infos", mapProviderKey)
}

func (c *Client) GetProviderKey(ctx context.Context, provider, keyUUID string) (*ProviderKeyRow, error) {
	seg, err := providerSeg(provider)
	if err != nil {
		return nil, err
	}
	var out struct {
		Info json.RawMessage `json:"api_key_info"`
	}
	if err := c.get(ctx, genAI+"/"+seg+"/keys/"+enc(keyUUID), &out); err != nil {
		return nil, err
	}
	row, err := mapProviderKey(out.Info)
	return &row, err
}

func (c *Client) CreateProviderKey(ctx context.Context, provider, name, apiKey string) (*ProviderKeyRow, error) {
	seg, err := providerSeg(provider)
	if err != nil {
		return nil, err
	}
	if trim(name) == "" {
		return nil, errRequired("key name")
	}
	if trim(apiKey) == "" {
		return nil, errRequired("the provider API key")
	}
	var out struct {
		Info json.RawMessage `json:"api_key_info"`
	}
	if err := c.post(ctx, genAI+"/"+seg+"/keys",
		map[string]any{"name": trim(name), "api_key": trim(apiKey)}, &out); err != nil {
		return nil, err
	}
	row, err := mapProviderKey(out.Info)
	return &row, err
}

func (c *Client) UpdateProviderKey(ctx context.Context, provider, keyUUID, name, apiKey string) error {
	seg, err := providerSeg(provider)
	if err != nil {
		return err
	}
	b := body{"api_key_uuid": trim(keyUUID)}.setStr("name", name).setStr("api_key", apiKey)
	return c.put(ctx, genAI+"/"+seg+"/keys/"+enc(keyUUID), b, nil)
}

func (c *Client) DeleteProviderKey(ctx context.Context, provider, keyUUID string) error {
	seg, err := providerSeg(provider)
	if err != nil {
		return err
	}
	return c.del(ctx, genAI+"/"+seg+"/keys/"+enc(keyUUID))
}

// ListProviderKeyAgents reports which agents are using a provider key — check
// before deleting one.
func (c *Client) ListProviderKeyAgents(ctx context.Context, provider, keyUUID string) ([]AgentRow, error) {
	seg, err := providerSeg(provider)
	if err != nil {
		return nil, err
	}
	return listRows(ctx, c, genAI+"/"+seg+"/keys/"+enc(keyUUID)+"/agents", "agents", mapAgent)
}

// ---- loosely-typed helpers ----------------------------------------------

// Several endpoints return payloads whose shape the API docs leave open
// (presets, catalog entries, GPU configs). Rather than freeze a struct that
// will drift, these return the decoded JSON for the detail view to render.

func (c *Client) getLoose(ctx context.Context, path, key string) (map[string]any, error) {
	var out map[string]any
	if err := c.get(ctx, path, &out); err != nil {
		return nil, err
	}
	return unwrap(out, key), nil
}

func (c *Client) listLoose(ctx context.Context, path string, keys ...string) ([]map[string]any, error) {
	var out map[string]json.RawMessage
	if err := c.get(ctx, path, &out); err != nil {
		return nil, err
	}
	for _, k := range keys {
		raw, ok := out[k]
		if !ok {
			continue
		}
		var rows []map[string]any
		if err := json.Unmarshal(raw, &rows); err == nil {
			return rows, nil
		}
	}
	return nil, nil
}

// unwrap pulls the single named object out of an envelope, falling back to the
// envelope itself when the API returned the object bare.
func unwrap(envelope map[string]any, key string) map[string]any {
	if v, ok := envelope[key]; ok {
		if m, ok := v.(map[string]any); ok {
			return m
		}
	}
	return envelope
}
