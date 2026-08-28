package gradient

import (
	"context"
	"encoding/json"
)

// Dedicated GPU inference and managed vector databases sit beside /gen-ai on
// the same host with the same auth, so they live in this client too.

const (
	dedicatedBase = "/dedicated-inferences"
	vectorBase    = "/vector-databases"
)

// ---- dedicated inference -------------------------------------------------

// CreateDedicatedReq wraps the deployment spec. Spec must carry at least
// name, region and one model deployment.
type CreateDedicatedReq struct {
	Spec         map[string]any
	AccessTokens any
}

func (c *Client) ListDedicatedInferences(ctx context.Context) ([]DedicatedRow, error) {
	return listRows(ctx, c, dedicatedBase, "dedicated_inferences", mapDedicated)
}

func (c *Client) GetDedicatedInference(ctx context.Context, id string) (map[string]any, error) {
	return c.getLoose(ctx, dedicatedBase+"/"+enc(id), "dedicated_inference")
}

func (c *Client) CreateDedicatedInference(ctx context.Context, r CreateDedicatedReq) (map[string]any, error) {
	spec := r.Spec
	if spec == nil {
		spec = map[string]any{}
	}
	if trim(str(spec["name"])) == "" {
		return nil, errRequired("deployment name")
	}
	if trim(str(spec["region"])) == "" {
		return nil, errRequired("region")
	}
	deployments, _ := spec["model_deployments"].([]any)
	if len(deployments) == 0 {
		return nil, errRequired("at least one model deployment")
	}
	b := body{"spec": spec}.setAny("access_tokens", r.AccessTokens)
	var out map[string]any
	if err := c.post(ctx, dedicatedBase, b, &out); err != nil {
		return nil, err
	}
	return unwrap(out, "dedicated_inference"), nil
}

func (c *Client) UpdateDedicatedInference(ctx context.Context, id string, fields map[string]any) error {
	return c.patch(ctx, dedicatedBase+"/"+enc(id), fields, nil)
}

func (c *Client) DeleteDedicatedInference(ctx context.Context, id string) error {
	return c.del(ctx, dedicatedBase+"/"+enc(id))
}

func (c *Client) ListDedicatedAccelerators(ctx context.Context, id string) ([]AcceleratorRow, error) {
	return listRows(ctx, c, dedicatedBase+"/"+enc(id)+"/accelerators", "accelerators", mapAccelerator)
}

func (c *Client) GetDedicatedAccelerator(ctx context.Context, id, acceleratorID string) (map[string]any, error) {
	var out map[string]any
	err := c.get(ctx, dedicatedBase+"/"+enc(id)+"/accelerators/"+enc(acceleratorID), &out)
	return out, err
}

// GetDedicatedCA returns the CA certificate a client needs to trust the
// deployment's private endpoint.
func (c *Client) GetDedicatedCA(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	err := c.get(ctx, dedicatedBase+"/"+enc(id)+"/ca", &out)
	return out, err
}

func (c *Client) ListDedicatedTokens(ctx context.Context, id string) ([]DedicatedTokenRow, error) {
	return listRows(ctx, c, dedicatedBase+"/"+enc(id)+"/tokens", "tokens", mapDedicatedToken)
}

func (c *Client) CreateDedicatedToken(ctx context.Context, id, name string) (map[string]any, error) {
	var out map[string]any
	err := c.post(ctx, dedicatedBase+"/"+enc(id)+"/tokens", map[string]any{"name": trim(name)}, &out)
	return out, err
}

func (c *Client) RevokeDedicatedToken(ctx context.Context, id, tokenID string) error {
	return c.del(ctx, dedicatedBase+"/"+enc(id)+"/tokens/"+enc(tokenID))
}

func (c *Client) ListDedicatedSizes(ctx context.Context) ([]DedicatedSizeRow, error) {
	return listRows(ctx, c, dedicatedBase+"/sizes", "sizes", mapDedicatedSize)
}

func (c *Client) GetDedicatedGPUModelConfig(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := c.get(ctx, dedicatedBase+"/gpu-model-config", &out)
	return out, err
}

// ---- vector databases ----------------------------------------------------

type CreateVectorDBReq struct {
	Name      string
	Region    string
	Size      string
	ProjectID string
	Tags      []string
}

func (c *Client) ListVectorDatabases(ctx context.Context) ([]VectorDBRow, error) {
	return listRows(ctx, c, vectorBase, "vector_databases", mapVectorDB)
}

func (c *Client) GetVectorDatabase(ctx context.Context, id string) (map[string]any, error) {
	return c.getLoose(ctx, vectorBase+"/"+enc(id), "vector_database")
}

func (c *Client) CreateVectorDatabase(ctx context.Context, r CreateVectorDBReq) (*VectorDBRow, error) {
	b := body{}.
		setStr("name", r.Name).
		setStr("region", r.Region).
		setStr("size", r.Size).
		setStr("project_id", r.ProjectID).
		setStrs("tags", r.Tags)
	if _, ok := b["name"]; !ok {
		return nil, errRequired("vector database name")
	}
	var out struct {
		DB json.RawMessage `json:"vector_database"`
	}
	if err := c.post(ctx, vectorBase, b, &out); err != nil {
		return nil, err
	}
	if len(out.DB) == 0 {
		return nil, nil
	}
	row, err := mapVectorDB(out.DB)
	return &row, err
}

func (c *Client) UpdateVectorDatabase(ctx context.Context, id string, fields map[string]any) error {
	return c.put(ctx, vectorBase+"/"+enc(id), fields, nil)
}

func (c *Client) DeleteVectorDatabase(ctx context.Context, id string) error {
	return c.del(ctx, vectorBase+"/"+enc(id))
}

func (c *Client) ResizeVectorDatabase(ctx context.Context, id, size string) error {
	if trim(size) == "" {
		return errRequired("size")
	}
	return c.post(ctx, vectorBase+"/"+enc(id)+"/resize", map[string]any{"size": trim(size)}, nil)
}

// SetVectorDatabaseTags replaces the whole tag set, so an empty list has to
// reach the API as an empty array rather than being dropped.
func (c *Client) SetVectorDatabaseTags(ctx context.Context, id string, tags []string) error {
	if tags == nil {
		tags = []string{}
	}
	return c.put(ctx, vectorBase+"/"+enc(id)+"/tags", map[string]any{"tags": tags}, nil)
}

func (c *Client) ListVectorDatabaseBackups(ctx context.Context, id string) ([]VectorDBBackupRow, error) {
	return listRows(ctx, c, vectorBase+"/"+enc(id)+"/backups", "backups", mapVectorDBBackup)
}

func (c *Client) GetVectorDatabaseRestoreStatus(ctx context.Context, id, backupID string) (map[string]any, error) {
	var out map[string]any
	err := c.get(ctx, vectorBase+"/"+enc(id)+"/backups/"+enc(backupID)+"/restore", &out)
	return out, err
}

func (c *Client) RestoreVectorDatabase(ctx context.Context, id, backupID string) error {
	return c.post(ctx, vectorBase+"/"+enc(id)+"/backups/"+enc(backupID)+"/restore", nil, nil)
}

func (c *Client) GetVectorDatabaseCredentials(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	err := c.get(ctx, vectorBase+"/"+enc(id)+"/credentials", &out)
	return out, err
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
