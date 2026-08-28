package gradient

import (
	"context"
	"encoding/json"
)

// ---- knowledge bases -----------------------------------------------------

type CreateKnowledgeBaseReq struct {
	Name               string
	ProjectID          string
	Region             string
	DatabaseID         string
	EmbeddingModelUUID string
	VPCUUID            string
	// Size is the OpenSearch plan the index runs on, not a chunk size.
	Size            string
	Tags            []string
	Datasources     []any
	RerankingModel  string
	RerankingEnable *bool
}

func (c *Client) ListKnowledgeBases(ctx context.Context) ([]KnowledgeBaseRow, error) {
	return listRows(ctx, c, genAI+"/knowledge_bases", "knowledge_bases", mapKnowledgeBase)
}

func (c *Client) GetKnowledgeBase(ctx context.Context, uuid string) (*KnowledgeBaseRow, error) {
	var out struct {
		KB json.RawMessage `json:"knowledge_base"`
	}
	if err := c.get(ctx, genAI+"/knowledge_bases/"+enc(uuid), &out); err != nil {
		return nil, err
	}
	row, err := mapKnowledgeBase(out.KB)
	return &row, err
}

func (c *Client) CreateKnowledgeBase(ctx context.Context, r CreateKnowledgeBaseReq) (*KnowledgeBaseRow, error) {
	b := body{}.
		setStr("name", r.Name).
		setStr("project_id", r.ProjectID).
		setStr("region", r.Region).
		setStr("database_id", r.DatabaseID).
		setStr("embedding_model_uuid", r.EmbeddingModelUUID).
		setStr("vpc_uuid", r.VPCUUID).
		setStr("size", r.Size).
		setStrs("tags", r.Tags)
	if len(r.Datasources) > 0 {
		b["datasources"] = r.Datasources
	}
	// Reranking is off unless asked for, and naming a model implies enabling it.
	if r.RerankingEnable != nil || trim(r.RerankingModel) != "" {
		enabled := trim(r.RerankingModel) != ""
		if r.RerankingEnable != nil {
			enabled = *r.RerankingEnable
		}
		cfg := body{"enabled": enabled}.setStr("model", r.RerankingModel)
		b["reranking_config"] = cfg
	}
	if _, ok := b["name"]; !ok {
		return nil, errRequired("knowledge base name")
	}
	var out struct {
		KB json.RawMessage `json:"knowledge_base"`
	}
	if err := c.post(ctx, genAI+"/knowledge_bases", b, &out); err != nil {
		return nil, err
	}
	row, err := mapKnowledgeBase(out.KB)
	return &row, err
}

func (c *Client) UpdateKnowledgeBase(ctx context.Context, uuid string, fields map[string]any) error {
	return c.put(ctx, genAI+"/knowledge_bases/"+enc(uuid), fields, nil)
}

func (c *Client) DeleteKnowledgeBase(ctx context.Context, uuid string) error {
	return c.del(ctx, genAI+"/knowledge_bases/"+enc(uuid))
}

// ---- data sources --------------------------------------------------------

// AddDataSourceReq carries exactly one of the five source kinds. The helpers
// below build the shapes the API expects.
type AddDataSourceReq struct {
	AWSDataSource        any
	SpacesDataSource     any
	WebCrawlerDataSource any
	DropboxDataSource    any
	FileUploadDataSource any
	ChunkingAlgorithm    string
	ChunkingOptions      any
}

// SpacesSource builds a Spaces-bucket data source.
func SpacesSource(bucket, itemPath, region string) map[string]any {
	return body{}.setStr("bucket_name", bucket).setStr("item_path", itemPath).setStr("region", region)
}

// AWSSource builds an S3 data source. The key pair is stored by the API.
func AWSSource(bucket, itemPath, region, keyID, secretKey string) map[string]any {
	return body{}.
		setStr("bucket_name", bucket).
		setStr("item_path", itemPath).
		setStr("region", region).
		setStr("key_id", keyID).
		setStr("secret_key", secretKey)
}

// WebCrawlerSource builds a crawler data source. crawlingOption is one of
// UNKNOWN / SCOPED / PATH / DOMAIN / SUBDOMAINS.
func WebCrawlerSource(baseURL, crawlingOption string, embedMedia *bool) map[string]any {
	return body{}.setStr("base_url", baseURL).
		setStr("crawling_option", crawlingOption).
		setBool("embed_media", embedMedia)
}

// DropboxSource builds a Dropbox data source from an OAuth refresh token.
func DropboxSource(folder, refreshToken string) map[string]any {
	return body{}.setStr("folder", folder).setStr("refresh_token", refreshToken)
}

// FileUploadSource references a file already PUT to a presigned URL.
func FileUploadSource(originalFileName, storedObjectKey, size string) map[string]any {
	return body{}.
		setStr("original_file_name", originalFileName).
		setStr("stored_object_key", storedObjectKey).
		setStr("size_in_bytes", size)
}

func (c *Client) ListDataSources(ctx context.Context, kbUUID string) ([]DataSourceRow, error) {
	return listRows(ctx, c, genAI+"/knowledge_bases/"+enc(kbUUID)+"/data_sources",
		"knowledge_base_data_sources", mapDataSource)
}

func (c *Client) AddDataSource(ctx context.Context, kbUUID string, r AddDataSourceReq) (*DataSourceRow, error) {
	b := body{"knowledge_base_uuid": trim(kbUUID)}.
		setAny("aws_data_source", r.AWSDataSource).
		setAny("spaces_data_source", r.SpacesDataSource).
		setAny("web_crawler_data_source", r.WebCrawlerDataSource).
		setAny("dropbox_data_source", r.DropboxDataSource).
		setAny("file_upload_data_source", r.FileUploadDataSource).
		setStr("chunking_algorithm", r.ChunkingAlgorithm).
		setAny("chunking_options", r.ChunkingOptions)
	var out struct {
		DS json.RawMessage `json:"knowledge_base_data_source"`
	}
	if err := c.post(ctx, genAI+"/knowledge_bases/"+enc(kbUUID)+"/data_sources", b, &out); err != nil {
		return nil, err
	}
	row, err := mapDataSource(out.DS)
	return &row, err
}

func (c *Client) UpdateDataSource(ctx context.Context, kbUUID, dsUUID string, fields map[string]any) error {
	b := map[string]any{"knowledge_base_uuid": trim(kbUUID), "data_source_uuid": trim(dsUUID)}
	for k, v := range fields {
		b[k] = v
	}
	return c.put(ctx, genAI+"/knowledge_bases/"+enc(kbUUID)+"/data_sources/"+enc(dsUUID), b, nil)
}

func (c *Client) DeleteDataSource(ctx context.Context, kbUUID, dsUUID string) error {
	return c.del(ctx, genAI+"/knowledge_bases/"+enc(kbUUID)+"/data_sources/"+enc(dsUUID))
}

// PresignedUpload is one slot returned by CreateDataSourcePresignedURLs: PUT
// the file bytes at URL, then reference ObjectKey as a file-upload source.
type PresignedUpload struct {
	OriginalFileName string `json:"original_file_name"`
	PresignedURL     string `json:"presigned_url"`
	ObjectKey        string `json:"object_key"`
	ExpiresAt        string `json:"expires_at"`
}

// UploadFileSpec declares one file ahead of requesting its presigned URL.
type UploadFileSpec struct {
	OriginalFileName string `json:"original_file_name"`
	FileSize         string `json:"file_size"`
}

func (c *Client) CreateDataSourcePresignedURLs(ctx context.Context, files []UploadFileSpec) ([]PresignedUpload, error) {
	var out struct {
		Uploads []PresignedUpload `json:"uploads"`
	}
	if err := c.post(ctx, genAI+"/knowledge_bases/data_sources/file_upload_presigned_urls",
		map[string]any{"files": files}, &out); err != nil {
		return nil, err
	}
	return out.Uploads, nil
}

func (c *Client) ListKnowledgeBaseIndexingJobs(ctx context.Context, kbUUID string) ([]IndexingJobRow, error) {
	return listRows(ctx, c, genAI+"/knowledge_bases/"+enc(kbUUID)+"/indexing_jobs", "jobs", mapIndexingJob)
}

// ---- indexing jobs -------------------------------------------------------

func (c *Client) ListIndexingJobs(ctx context.Context) ([]IndexingJobRow, error) {
	return listRows(ctx, c, genAI+"/indexing_jobs", "jobs", mapIndexingJob)
}

func (c *Client) GetIndexingJob(ctx context.Context, uuid string) (*IndexingJobRow, error) {
	var out struct {
		Job indexingJobWire `json:"job"`
	}
	if err := c.get(ctx, genAI+"/indexing_jobs/"+enc(uuid), &out); err != nil {
		return nil, err
	}
	row := out.Job.row()
	return &row, nil
}

func (c *Client) StartIndexingJob(ctx context.Context, kbUUID string, dataSourceUUIDs []string) (*IndexingJobRow, error) {
	b := body{}.setStr("knowledge_base_uuid", kbUUID).setStrs("data_source_uuids", dataSourceUUIDs)
	var out struct {
		Job indexingJobWire `json:"job"`
	}
	if err := c.post(ctx, genAI+"/indexing_jobs", b, &out); err != nil {
		return nil, err
	}
	row := out.Job.row()
	return &row, nil
}

func (c *Client) CancelIndexingJob(ctx context.Context, uuid string) error {
	return c.put(ctx, genAI+"/indexing_jobs/"+enc(uuid)+"/cancel", map[string]any{"uuid": trim(uuid)}, nil)
}

func (c *Client) ListIndexingJobDataSources(ctx context.Context, uuid string) ([]IndexedDataSourceRow, error) {
	var out struct {
		Sources []indexedDataSourceWire `json:"indexed_data_sources"`
	}
	if err := c.get(ctx, genAI+"/indexing_jobs/"+enc(uuid)+"/data_sources", &out); err != nil {
		return nil, err
	}
	rows := make([]IndexedDataSourceRow, 0, len(out.Sources))
	for _, s := range out.Sources {
		rows = append(rows, s.row())
	}
	return rows, nil
}

// GetIndexingJobDetailsURL returns a signed URL to the job's full report.
func (c *Client) GetIndexingJobDetailsURL(ctx context.Context, uuid string) (map[string]any, error) {
	var out map[string]any
	err := c.get(ctx, genAI+"/indexing_jobs/"+enc(uuid)+"/details_signed_url", &out)
	return out, err
}

// ---- scheduled indexing --------------------------------------------------

type ScheduledIndexingReq struct {
	KnowledgeBaseUUID string
	CronExpression    string
	DataSourceUUIDs   []string
}

func (c *Client) CreateScheduledIndexing(ctx context.Context, r ScheduledIndexingReq) (map[string]any, error) {
	b := body{}.
		setStr("knowledge_base_uuid", r.KnowledgeBaseUUID).
		setStr("cron_expression", r.CronExpression).
		setStrs("data_source_uuids", r.DataSourceUUIDs)
	var out map[string]any
	err := c.post(ctx, genAI+"/scheduled-indexing", b, &out)
	return out, err
}

func (c *Client) GetScheduledIndexing(ctx context.Context, kbUUID string) (map[string]any, error) {
	var out map[string]any
	err := c.get(ctx, genAI+"/scheduled-indexing/knowledge-base/"+enc(kbUUID), &out)
	return out, err
}

func (c *Client) DeleteScheduledIndexing(ctx context.Context, uuid string) error {
	return c.del(ctx, genAI+"/scheduled-indexing/"+enc(uuid))
}

// ---- OAuth (Dropbox data sources) ---------------------------------------

func (c *Client) GetOAuthURL(ctx context.Context, provider, redirectURL string) (map[string]any, error) {
	q := queryString([2]string{"provider", trim(provider)}, [2]string{"redirect_url", trim(redirectURL)})
	var out map[string]any
	err := c.get(ctx, genAI+"/oauth2/url"+q, &out)
	return out, err
}

func (c *Client) CreateDropboxTokens(ctx context.Context, code, redirectURL string) (map[string]any, error) {
	b := body{}.setStr("code", code).setStr("redirect_url", redirectURL)
	var out map[string]any
	err := c.post(ctx, genAI+"/oauth2/dropbox/tokens", b, &out)
	return out, err
}
