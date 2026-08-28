package gradient

import (
	"encoding/json"
	"fmt"
	"strings"
)

// The wire structs below mirror the JSON the Gradient API returns; the Row
// structs are the flattened, display-ready shapes the TUI renders. Keeping
// them apart means a schema addition is a field on the wire struct, not a
// change to every table.

type AgentRow struct {
	UUID             string
	Name             string
	Instruction      string
	Description      string
	Region           string
	ProjectID        string
	Model            string
	ModelUUID        string
	Visibility       string
	URL              string
	DeploymentStatus string
	KnowledgeBases   int
	ChildAgents      int
	Functions        int
	Guardrails       int
	Tags             []string
	WorkspaceUUID    string
	CreatedAt        string
	UpdatedAt        string
}

type agentWire struct {
	UUID        string `json:"uuid"`
	Name        string `json:"name"`
	Instruction string `json:"instruction"`
	Description string `json:"description"`
	Region      string `json:"region"`
	ProjectID   string `json:"project_id"`
	Model       *struct {
		UUID string `json:"uuid"`
		Name string `json:"name"`
	} `json:"model"`
	Deployment *struct {
		Visibility string `json:"visibility"`
		URL        string `json:"url"`
		Status     string `json:"status"`
	} `json:"deployment"`
	KnowledgeBases []json.RawMessage `json:"knowledge_bases"`
	ChildAgents    []json.RawMessage `json:"child_agents"`
	Functions      []json.RawMessage `json:"functions"`
	Guardrails     []json.RawMessage `json:"guardrails"`
	Tags           []string          `json:"tags"`
	Workspace      *struct {
		UUID string `json:"uuid"`
	} `json:"workspace"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func (a agentWire) row() AgentRow {
	row := AgentRow{
		UUID:           a.UUID,
		Name:           a.Name,
		Instruction:    a.Instruction,
		Description:    a.Description,
		Region:         a.Region,
		ProjectID:      a.ProjectID,
		KnowledgeBases: len(a.KnowledgeBases),
		ChildAgents:    len(a.ChildAgents),
		Functions:      len(a.Functions),
		Guardrails:     len(a.Guardrails),
		Tags:           a.Tags,
		CreatedAt:      a.CreatedAt,
		UpdatedAt:      a.UpdatedAt,
	}
	if a.Model != nil {
		row.ModelUUID = a.Model.UUID
		row.Model = a.Model.Name
		if row.Model == "" {
			row.Model = a.Model.UUID
		}
	}
	if a.Deployment != nil {
		row.Visibility = a.Deployment.Visibility
		row.URL = a.Deployment.URL
		row.DeploymentStatus = a.Deployment.Status
	}
	if a.Workspace != nil {
		row.WorkspaceUUID = a.Workspace.UUID
	}
	return row
}

func mapAgent(raw json.RawMessage) (AgentRow, error) {
	w, err := decode[agentWire](raw)
	return w.row(), err
}

type ModelRow struct {
	UUID           string
	Name           string
	InferenceName  string
	Version        string
	Provider       string
	Usecases       string
	IsFoundational bool
	UploadComplete bool
	AgreementName  string
	CreatedAt      string
	UpdatedAt      string
}

type modelWire struct {
	UUID          string `json:"uuid"`
	Name          string `json:"name"`
	InferenceName string `json:"inference_name"`
	Version       *struct {
		Major int `json:"major"`
		Minor int `json:"minor"`
		Patch int `json:"patch"`
	} `json:"version"`
	Provider       string   `json:"provider"`
	Usecases       []string `json:"usecases"`
	IsFoundational bool     `json:"is_foundational"`
	UploadComplete *bool    `json:"upload_complete"`
	Agreement      *struct {
		Name string `json:"name"`
	} `json:"agreement"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func (m modelWire) row() ModelRow {
	row := ModelRow{
		UUID:           m.UUID,
		Name:           m.Name,
		InferenceName:  m.InferenceName,
		Provider:       m.Provider,
		Usecases:       strings.Join(m.Usecases, ","),
		IsFoundational: m.IsFoundational,
		UploadComplete: m.UploadComplete == nil || *m.UploadComplete,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
	}
	if m.Version != nil {
		row.Version = fmt.Sprintf("%d.%d.%d", m.Version.Major, m.Version.Minor, m.Version.Patch)
	}
	if m.Agreement != nil {
		row.AgreementName = m.Agreement.Name
	}
	return row
}

func mapModel(raw json.RawMessage) (ModelRow, error) {
	w, err := decode[modelWire](raw)
	return w.row(), err
}

type CustomModelRow struct {
	UUID        string
	Name        string
	Description string
	Status      string
	SourceType  string
	RepoID      string
	GPURegion   string
	CreatedAt   string
	UpdatedAt   string
}

type customModelWire struct {
	UUID        string `json:"uuid"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"status"`
	SourceRef   *struct {
		SourceType string `json:"source_type"`
		RepoID     string `json:"repo_id"`
	} `json:"source_ref"`
	PreferredGPURegion string `json:"preferred_gpu_region"`
	CreatedAt          string `json:"created_at"`
	UpdatedAt          string `json:"updated_at"`
}

func mapCustomModel(raw json.RawMessage) (CustomModelRow, error) {
	w, err := decode[customModelWire](raw)
	row := CustomModelRow{
		UUID:        w.UUID,
		Name:        w.Name,
		Description: w.Description,
		Status:      w.Status,
		GPURegion:   w.PreferredGPURegion,
		CreatedAt:   w.CreatedAt,
		UpdatedAt:   w.UpdatedAt,
	}
	if w.SourceRef != nil {
		row.SourceType = w.SourceRef.SourceType
		row.RepoID = w.SourceRef.RepoID
	}
	return row, err
}

type RouterRow struct {
	UUID           string
	Name           string
	Description    string
	Regions        string
	FallbackModels string
	PolicyCount    int
	CreatedAt      string
	UpdatedAt      string
}

type routerWire struct {
	UUID           string            `json:"uuid"`
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	Regions        []string          `json:"regions"`
	FallbackModels []json.RawMessage `json:"fallback_models"`
	Policies       []json.RawMessage `json:"policies"`
	CreatedAt      string            `json:"created_at"`
	UpdatedAt      string            `json:"updated_at"`
}

func mapRouter(raw json.RawMessage) (RouterRow, error) {
	w, err := decode[routerWire](raw)
	row := RouterRow{
		UUID:        w.UUID,
		Name:        w.Name,
		Description: w.Description,
		Regions:     strings.Join(w.Regions, ","),
		PolicyCount: len(w.Policies),
		CreatedAt:   w.CreatedAt,
		UpdatedAt:   w.UpdatedAt,
	}
	// A fallback model is either a bare string or an object with name/uuid.
	names := make([]string, 0, len(w.FallbackModels))
	for _, fm := range w.FallbackModels {
		var s string
		if json.Unmarshal(fm, &s) == nil {
			names = append(names, s)
			continue
		}
		var obj struct {
			Name string `json:"name"`
			UUID string `json:"uuid"`
		}
		if json.Unmarshal(fm, &obj) == nil {
			if obj.Name != "" {
				names = append(names, obj.Name)
			} else {
				names = append(names, obj.UUID)
			}
		}
	}
	row.FallbackModels = strings.Join(names, ",")
	return row, err
}

type KnowledgeBaseRow struct {
	UUID                  string
	Name                  string
	Region                string
	ProjectID             string
	DatabaseID            string
	EmbeddingModelUUID    string
	IsPublic              bool
	LastIndexingJobStatus string
	LastIndexedAt         string
	Tags                  []string
	CreatedAt             string
	UpdatedAt             string
}

type knowledgeBaseWire struct {
	UUID               string `json:"uuid"`
	Name               string `json:"name"`
	Region             string `json:"region"`
	ProjectID          string `json:"project_id"`
	DatabaseID         string `json:"database_id"`
	EmbeddingModelUUID string `json:"embedding_model_uuid"`
	IsPublic           bool   `json:"is_public"`
	LastIndexingJob    *struct {
		Status     string `json:"status"`
		FinishedAt string `json:"finished_at"`
	} `json:"last_indexing_job"`
	Tags      []string `json:"tags"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

func mapKnowledgeBase(raw json.RawMessage) (KnowledgeBaseRow, error) {
	w, err := decode[knowledgeBaseWire](raw)
	row := KnowledgeBaseRow{
		UUID:               w.UUID,
		Name:               w.Name,
		Region:             w.Region,
		ProjectID:          w.ProjectID,
		DatabaseID:         w.DatabaseID,
		EmbeddingModelUUID: w.EmbeddingModelUUID,
		IsPublic:           w.IsPublic,
		Tags:               w.Tags,
		CreatedAt:          w.CreatedAt,
		UpdatedAt:          w.UpdatedAt,
	}
	if w.LastIndexingJob != nil {
		row.LastIndexingJobStatus = w.LastIndexingJob.Status
		row.LastIndexedAt = w.LastIndexingJob.FinishedAt
	}
	return row, err
}

type DataSourceRow struct {
	UUID                  string
	Kind                  string
	Location              string
	ChunkingAlgorithm     string
	LastIndexingJobStatus string
	CreatedAt             string
	UpdatedAt             string
}

type bucketPath struct {
	BucketName string `json:"bucket_name"`
	ItemPath   string `json:"item_path"`
}

type dataSourceWire struct {
	UUID                 string      `json:"uuid"`
	SpacesDataSource     *bucketPath `json:"spaces_data_source"`
	AWSDataSource        *bucketPath `json:"aws_data_source"`
	WebCrawlerDataSource *struct {
		BaseURL string `json:"base_url"`
	} `json:"web_crawler_data_source"`
	DropboxDataSource *struct {
		Folder string `json:"folder"`
	} `json:"dropbox_data_source"`
	FileUploadDataSource *struct {
		OriginalFileName string `json:"original_file_name"`
	} `json:"file_upload_data_source"`
	ChunkingAlgorithm string `json:"chunking_algorithm"`
	LastIndexingJob   *struct {
		Status string `json:"status"`
	} `json:"last_indexing_job"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// A data source is exactly one of several mutually exclusive kinds; flatten it
// to a kind plus a human-readable location for the table.
func mapDataSource(raw json.RawMessage) (DataSourceRow, error) {
	w, err := decode[dataSourceWire](raw)
	row := DataSourceRow{
		UUID:              w.UUID,
		Kind:              "unknown",
		ChunkingAlgorithm: w.ChunkingAlgorithm,
		CreatedAt:         w.CreatedAt,
		UpdatedAt:         w.UpdatedAt,
	}
	switch {
	case w.SpacesDataSource != nil:
		row.Kind = "spaces"
		row.Location = w.SpacesDataSource.BucketName + "/" + w.SpacesDataSource.ItemPath
	case w.AWSDataSource != nil:
		row.Kind = "aws-s3"
		row.Location = w.AWSDataSource.BucketName + "/" + w.AWSDataSource.ItemPath
	case w.WebCrawlerDataSource != nil:
		row.Kind = "web-crawler"
		row.Location = w.WebCrawlerDataSource.BaseURL
	case w.DropboxDataSource != nil:
		row.Kind = "dropbox"
		row.Location = w.DropboxDataSource.Folder
	case w.FileUploadDataSource != nil:
		row.Kind = "file-upload"
		row.Location = w.FileUploadDataSource.OriginalFileName
	}
	if w.LastIndexingJob != nil {
		row.LastIndexingJobStatus = w.LastIndexingJob.Status
	}
	return row, err
}

type IndexingJobRow struct {
	UUID                 string
	KnowledgeBaseUUID    string
	Phase                string
	Status               string
	StartedAt            string
	FinishedAt           string
	TotalDatasources     int
	CompletedDatasources int
	Tokens               int
	CreatedAt            string
	UpdatedAt            string
}

type indexingJobWire struct {
	UUID                 string   `json:"uuid"`
	KnowledgeBaseUUID    string   `json:"knowledge_base_uuid"`
	DataSourceUUIDs      []string `json:"data_source_uuids"`
	Phase                string   `json:"phase"`
	Status               string   `json:"status"`
	StartedAt            string   `json:"started_at"`
	FinishedAt           string   `json:"finished_at"`
	TotalDatasources     int      `json:"total_datasources"`
	CompletedDatasources int      `json:"completed_datasources"`
	Tokens               int      `json:"tokens"`
	CreatedAt            string   `json:"created_at"`
	UpdatedAt            string   `json:"updated_at"`
}

func (w indexingJobWire) row() IndexingJobRow {
	row := IndexingJobRow{
		UUID:                 w.UUID,
		KnowledgeBaseUUID:    w.KnowledgeBaseUUID,
		Phase:                w.Phase,
		Status:               w.Status,
		StartedAt:            w.StartedAt,
		FinishedAt:           w.FinishedAt,
		TotalDatasources:     w.TotalDatasources,
		CompletedDatasources: w.CompletedDatasources,
		Tokens:               w.Tokens,
		CreatedAt:            w.CreatedAt,
		UpdatedAt:            w.UpdatedAt,
	}
	if row.KnowledgeBaseUUID == "" && len(w.DataSourceUUIDs) > 0 {
		row.KnowledgeBaseUUID = w.DataSourceUUIDs[0]
	}
	if row.Status == "" {
		row.Status = w.Phase
	}
	return row
}

func mapIndexingJob(raw json.RawMessage) (IndexingJobRow, error) {
	w, err := decode[indexingJobWire](raw)
	return w.row(), err
}

type APIKeyRow struct {
	UUID string
	Name string
	// Only ever populated on create/regenerate; a list never returns it.
	SecretKey string
	CreatedBy string
	CreatedAt string
	DeletedAt string
}

type apiKeyWire struct {
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	SecretKey string `json:"secret_key"`
	CreatedBy string `json:"created_by"`
	CreatedAt string `json:"created_at"`
	DeletedAt string `json:"deleted_at"`
}

func (w apiKeyWire) row() APIKeyRow {
	return APIKeyRow(w)
}

func mapAPIKey(raw json.RawMessage) (APIKeyRow, error) {
	w, err := decode[apiKeyWire](raw)
	return w.row(), err
}

type ProviderKeyRow struct {
	UUID      string
	Name      string
	CreatedBy string
	CreatedAt string
	UpdatedAt string
	DeletedAt string
}

type providerKeyWire struct {
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	CreatedBy string `json:"created_by"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	DeletedAt string `json:"deleted_at"`
}

func mapProviderKey(raw json.RawMessage) (ProviderKeyRow, error) {
	w, err := decode[providerKeyWire](raw)
	return ProviderKeyRow(w), err
}

type MetricRow struct {
	UUID        string
	Name        string
	Description string
	Type        string
	ValueType   string
	RangeMin    float64
	RangeMax    float64
	Inverted    bool
}

type metricWire struct {
	MetricUUID      string  `json:"metric_uuid"`
	UUID            string  `json:"uuid"`
	MetricName      string  `json:"metric_name"`
	Name            string  `json:"name"`
	Description     string  `json:"description"`
	MetricType      string  `json:"metric_type"`
	Type            string  `json:"type"`
	MetricValueType string  `json:"metric_value_type"`
	RangeMin        float64 `json:"range_min"`
	RangeMax        float64 `json:"range_max"`
	Inverted        bool    `json:"inverted"`
}

func (w metricWire) row() MetricRow {
	return MetricRow{
		UUID:        firstNonEmpty(w.MetricUUID, w.UUID),
		Name:        firstNonEmpty(w.MetricName, w.Name),
		Description: w.Description,
		Type:        firstNonEmpty(w.MetricType, w.Type),
		ValueType:   w.MetricValueType,
		RangeMin:    w.RangeMin,
		RangeMax:    w.RangeMax,
		Inverted:    w.Inverted,
	}
}

type DatasetRow struct {
	UUID           string
	Name           string
	FileSize       string
	RowCount       int
	CreatedAt      string
	CreatedByEmail string
}

type datasetWire struct {
	EvaluationDatasetUUID string `json:"evaluation_dataset_uuid"`
	UUID                  string `json:"uuid"`
	Name                  string `json:"name"`
	FileSize              string `json:"file_size"`
	RowCount              int    `json:"row_count"`
	CreatedAt             string `json:"created_at"`
	CreatedByUserEmail    string `json:"created_by_user_email"`
}

func mapDataset(raw json.RawMessage) (DatasetRow, error) {
	w, err := decode[datasetWire](raw)
	return DatasetRow{
		UUID:           firstNonEmpty(w.EvaluationDatasetUUID, w.UUID),
		Name:           w.Name,
		FileSize:       w.FileSize,
		RowCount:       w.RowCount,
		CreatedAt:      w.CreatedAt,
		CreatedByEmail: w.CreatedByUserEmail,
	}, err
}

type TestCaseRow struct {
	UUID        string
	Name        string
	Description string
	Version     int
	DatasetUUID string
	DatasetName string
	MetricCount int
	StarMetric  string
	TotalRuns   int
	CreatedAt   string
	UpdatedAt   string
}

type testCaseWire struct {
	TestCaseUUID string `json:"test_case_uuid"`
	UUID         string `json:"uuid"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Version      int    `json:"version"`
	DatasetUUID  string `json:"dataset_uuid"`
	Dataset      *struct {
		DatasetUUID string `json:"dataset_uuid"`
		DatasetName string `json:"dataset_name"`
	} `json:"dataset"`
	Metrics    []json.RawMessage `json:"metrics"`
	StarMetric *struct {
		MetricName string `json:"metric_name"`
	} `json:"star_metric"`
	TotalRuns int    `json:"total_runs"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func (w testCaseWire) row() TestCaseRow {
	row := TestCaseRow{
		UUID:        firstNonEmpty(w.TestCaseUUID, w.UUID),
		Name:        w.Name,
		Description: w.Description,
		Version:     w.Version,
		DatasetUUID: w.DatasetUUID,
		MetricCount: len(w.Metrics),
		TotalRuns:   w.TotalRuns,
		CreatedAt:   w.CreatedAt,
		UpdatedAt:   w.UpdatedAt,
	}
	if w.Dataset != nil {
		if row.DatasetUUID == "" {
			row.DatasetUUID = w.Dataset.DatasetUUID
		}
		row.DatasetName = w.Dataset.DatasetName
	}
	if w.StarMetric != nil {
		row.StarMetric = w.StarMetric.MetricName
	}
	return row
}

type EvaluationRunRow struct {
	UUID            string
	Name            string
	Status          string
	AgentUUID       string
	AgentName       string
	TestCaseUUID    string
	TestCaseName    string
	PassStatus      string
	StarMetricValue string
	QueuedAt        string
	StartedAt       string
	FinishedAt      string
	CreatedAt       string
}

type evaluationRunWire struct {
	EvaluationRunUUID string `json:"evaluation_run_uuid"`
	UUID              string `json:"uuid"`
	RunName           string `json:"run_name"`
	Name              string `json:"name"`
	Status            string `json:"status"`
	AgentUUID         string `json:"agent_uuid"`
	AgentName         string `json:"agent_name"`
	TestCaseUUID      string `json:"test_case_uuid"`
	TestCaseName      string `json:"test_case_name"`
	PassStatus        *bool  `json:"pass_status"`
	StarMetricResult  *struct {
		NumberValue *float64 `json:"number_value"`
	} `json:"star_metric_result"`
	QueuedAt   string `json:"queued_at"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
	CreatedAt  string `json:"created_at"`
}

func (w evaluationRunWire) row() EvaluationRunRow {
	row := EvaluationRunRow{
		UUID:         firstNonEmpty(w.EvaluationRunUUID, w.UUID),
		Name:         firstNonEmpty(w.RunName, w.Name),
		Status:       w.Status,
		AgentUUID:    w.AgentUUID,
		AgentName:    w.AgentName,
		TestCaseUUID: w.TestCaseUUID,
		TestCaseName: w.TestCaseName,
		QueuedAt:     w.QueuedAt,
		StartedAt:    w.StartedAt,
		FinishedAt:   w.FinishedAt,
		CreatedAt:    w.CreatedAt,
	}
	if w.PassStatus != nil {
		row.PassStatus = "fail"
		if *w.PassStatus {
			row.PassStatus = "pass"
		}
	}
	if w.StarMetricResult != nil && w.StarMetricResult.NumberValue != nil {
		row.StarMetricValue = fmt.Sprintf("%g", *w.StarMetricResult.NumberValue)
	}
	return row
}

type ModelEvalRunRow struct {
	UUID           string
	Name           string
	Status         string
	CandidateModel string
	JudgeModel     string
	DatasetUUID    string
	DatasetName    string
	MetricCount    int
	StartedAt      string
	FinishedAt     string
	CreatedAt      string
}

type namedRef struct {
	Name string `json:"name"`
}

type modelEvalRunWire struct {
	EvalRunUUID        string            `json:"eval_run_uuid"`
	UUID               string            `json:"uuid"`
	Name               string            `json:"name"`
	RunName            string            `json:"run_name"`
	Status             string            `json:"status"`
	CandidateModelName string            `json:"candidate_model_name"`
	CandidateModel     *namedRef         `json:"candidate_model"`
	JudgeModelName     string            `json:"judge_model_name"`
	JudgeModel         *namedRef         `json:"judge_model"`
	DatasetUUID        string            `json:"dataset_uuid"`
	DatasetName        string            `json:"dataset_name"`
	MetricUUIDs        []string          `json:"metric_uuids"`
	Metrics            []json.RawMessage `json:"metrics"`
	StartedAt          string            `json:"started_at"`
	FinishedAt         string            `json:"finished_at"`
	CreatedAt          string            `json:"created_at"`
}

func mapModelEvalRun(raw json.RawMessage) (ModelEvalRunRow, error) {
	w, err := decode[modelEvalRunWire](raw)
	row := ModelEvalRunRow{
		UUID:        firstNonEmpty(w.EvalRunUUID, w.UUID),
		Name:        firstNonEmpty(w.Name, w.RunName),
		Status:      w.Status,
		DatasetUUID: w.DatasetUUID,
		DatasetName: w.DatasetName,
		MetricCount: len(w.MetricUUIDs),
		StartedAt:   w.StartedAt,
		FinishedAt:  w.FinishedAt,
		CreatedAt:   w.CreatedAt,
	}
	if row.MetricCount == 0 {
		row.MetricCount = len(w.Metrics)
	}
	row.CandidateModel = w.CandidateModelName
	if row.CandidateModel == "" && w.CandidateModel != nil {
		row.CandidateModel = w.CandidateModel.Name
	}
	row.JudgeModel = w.JudgeModelName
	if row.JudgeModel == "" && w.JudgeModel != nil {
		row.JudgeModel = w.JudgeModel.Name
	}
	return row, err
}

type ModelEvalPresetRow struct {
	UUID           string
	Name           string
	Description    string
	CreatedAt      string
	DatasetUUID    string
	JudgeModelUUID string
	MetricCount    int
}

type modelEvalPresetWire struct {
	UUID           string            `json:"uuid"`
	EvalPresetUUID string            `json:"eval_preset_uuid"`
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	CreatedAt      string            `json:"created_at"`
	DatasetUUID    string            `json:"dataset_uuid"`
	JudgeModelUUID string            `json:"judge_model_uuid"`
	MetricUUIDs    []string          `json:"metric_uuids"`
	Metrics        []json.RawMessage `json:"metrics"`
}

func mapModelEvalPreset(raw json.RawMessage) (ModelEvalPresetRow, error) {
	w, err := decode[modelEvalPresetWire](raw)
	row := ModelEvalPresetRow{
		UUID:           firstNonEmpty(w.UUID, w.EvalPresetUUID),
		Name:           w.Name,
		Description:    w.Description,
		CreatedAt:      w.CreatedAt,
		DatasetUUID:    w.DatasetUUID,
		JudgeModelUUID: w.JudgeModelUUID,
		MetricCount:    len(w.MetricUUIDs),
	}
	if row.MetricCount == 0 {
		row.MetricCount = len(w.Metrics)
	}
	return row, err
}

type WorkspaceRow struct {
	UUID                    string
	Name                    string
	Description             string
	AgentCount              int
	EvaluationTestCaseCount int
	CreatedBy               string
	CreatedAt               string
	UpdatedAt               string
}

type workspaceWire struct {
	UUID                string            `json:"uuid"`
	Name                string            `json:"name"`
	Description         string            `json:"description"`
	Agents              []json.RawMessage `json:"agents"`
	EvaluationTestCases []json.RawMessage `json:"evaluation_test_cases"`
	CreatedByEmail      string            `json:"created_by_email"`
	CreatedBy           string            `json:"created_by"`
	CreatedAt           string            `json:"created_at"`
	UpdatedAt           string            `json:"updated_at"`
}

func mapWorkspace(raw json.RawMessage) (WorkspaceRow, error) {
	w, err := decode[workspaceWire](raw)
	return WorkspaceRow{
		UUID:                    w.UUID,
		Name:                    w.Name,
		Description:             w.Description,
		AgentCount:              len(w.Agents),
		EvaluationTestCaseCount: len(w.EvaluationTestCases),
		CreatedBy:               firstNonEmpty(w.CreatedByEmail, w.CreatedBy),
		CreatedAt:               w.CreatedAt,
		UpdatedAt:               w.UpdatedAt,
	}, err
}

type DedicatedRow struct {
	ID             string
	Name           string
	Region         string
	Status         string
	Version        int
	PublicEndpoint string
	Endpoint       string
	Models         string
	Accelerators   int
	CreatedAt      string
	UpdatedAt      string
}

type dedicatedWire struct {
	ID   string `json:"id"`
	UUID string `json:"uuid"`
	Name string `json:"name"`
	Spec *struct {
		Name                 string `json:"name"`
		Region               string `json:"region"`
		Version              int    `json:"version"`
		EnablePublicEndpoint *bool  `json:"enable_public_endpoint"`
		ModelDeployments     []struct {
			ModelSlug    string            `json:"model_slug"`
			ModelID      string            `json:"model_id"`
			Accelerators []json.RawMessage `json:"accelerators"`
		} `json:"model_deployments"`
	} `json:"spec"`
	Region    string `json:"region"`
	Status    string `json:"status"`
	Endpoint  string `json:"endpoint"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func mapDedicated(raw json.RawMessage) (DedicatedRow, error) {
	w, err := decode[dedicatedWire](raw)
	row := DedicatedRow{
		ID:             firstNonEmpty(w.ID, w.UUID),
		Name:           w.Name,
		Region:         w.Region,
		Status:         w.Status,
		Endpoint:       w.Endpoint,
		PublicEndpoint: "-",
		CreatedAt:      w.CreatedAt,
		UpdatedAt:      w.UpdatedAt,
	}
	if w.Spec != nil {
		row.Name = firstNonEmpty(w.Spec.Name, row.Name)
		row.Region = firstNonEmpty(w.Spec.Region, row.Region)
		row.Version = w.Spec.Version
		if w.Spec.EnablePublicEndpoint != nil {
			row.PublicEndpoint = "no"
			if *w.Spec.EnablePublicEndpoint {
				row.PublicEndpoint = "yes"
			}
		}
		var models []string
		for _, d := range w.Spec.ModelDeployments {
			if slug := firstNonEmpty(d.ModelSlug, d.ModelID); slug != "" {
				models = append(models, slug)
			}
			row.Accelerators += len(d.Accelerators)
		}
		row.Models = strings.Join(models, ",")
	}
	return row, err
}

type AcceleratorRow struct {
	ID        string
	Slug      string
	Scale     int
	Status    string
	Type      string
	CreatedAt string
}

type acceleratorWire struct {
	ID              string `json:"id"`
	UUID            string `json:"uuid"`
	AcceleratorSlug string `json:"accelerator_slug"`
	Slug            string `json:"slug"`
	Scale           int    `json:"scale"`
	Status          string `json:"status"`
	Type            string `json:"type"`
	CreatedAt       string `json:"created_at"`
}

func mapAccelerator(raw json.RawMessage) (AcceleratorRow, error) {
	w, err := decode[acceleratorWire](raw)
	return AcceleratorRow{
		ID:        firstNonEmpty(w.ID, w.UUID),
		Slug:      firstNonEmpty(w.AcceleratorSlug, w.Slug),
		Scale:     w.Scale,
		Status:    w.Status,
		Type:      w.Type,
		CreatedAt: w.CreatedAt,
	}, err
}

type DedicatedTokenRow struct {
	ID         string
	Name       string
	CreatedAt  string
	ExpiresAt  string
	LastUsedAt string
}

type dedicatedTokenWire struct {
	ID         string `json:"id"`
	UUID       string `json:"uuid"`
	Name       string `json:"name"`
	CreatedAt  string `json:"created_at"`
	ExpiresAt  string `json:"expires_at"`
	LastUsedAt string `json:"last_used_at"`
}

func mapDedicatedToken(raw json.RawMessage) (DedicatedTokenRow, error) {
	w, err := decode[dedicatedTokenWire](raw)
	return DedicatedTokenRow{
		ID:         firstNonEmpty(w.ID, w.UUID),
		Name:       w.Name,
		CreatedAt:  w.CreatedAt,
		ExpiresAt:  w.ExpiresAt,
		LastUsedAt: w.LastUsedAt,
	}, err
}

type DedicatedSizeRow struct {
	Slug         string
	Name         string
	GPUs         int
	GPUModel     string
	MemoryGiB    int
	VCPUs        int
	PricePerHour float64
	Regions      string
	Available    bool
}

type dedicatedSizeWire struct {
	Slug         string   `json:"slug"`
	Name         string   `json:"name"`
	GPUs         int      `json:"gpus"`
	GPUModel     string   `json:"gpu_model"`
	MemoryGiB    int      `json:"memory_gib"`
	VCPUs        int      `json:"vcpus"`
	PricePerHour float64  `json:"price_per_hour"`
	Regions      []string `json:"regions"`
	Available    *bool    `json:"available"`
}

func mapDedicatedSize(raw json.RawMessage) (DedicatedSizeRow, error) {
	w, err := decode[dedicatedSizeWire](raw)
	return DedicatedSizeRow{
		Slug:         w.Slug,
		Name:         w.Name,
		GPUs:         w.GPUs,
		GPUModel:     w.GPUModel,
		MemoryGiB:    w.MemoryGiB,
		VCPUs:        w.VCPUs,
		PricePerHour: w.PricePerHour,
		Regions:      strings.Join(w.Regions, ","),
		Available:    w.Available == nil || *w.Available,
	}, err
}

type VectorDBRow struct {
	ID        string
	Name      string
	Region    string
	Size      string
	Status    string
	ProjectID string
	Host      string
	Port      string
	Tags      []string
	CreatedAt string
}

type vectorDBWire struct {
	ID         string `json:"id"`
	UUID       string `json:"uuid"`
	Name       string `json:"name"`
	Region     string `json:"region"`
	Size       string `json:"size"`
	Status     string `json:"status"`
	ProjectID  string `json:"project_id"`
	Connection *struct {
		Host string      `json:"host"`
		Port json.Number `json:"port"`
	} `json:"connection"`
	Tags      []string `json:"tags"`
	CreatedAt string   `json:"created_at"`
}

func mapVectorDB(raw json.RawMessage) (VectorDBRow, error) {
	w, err := decode[vectorDBWire](raw)
	row := VectorDBRow{
		ID:        firstNonEmpty(w.ID, w.UUID),
		Name:      w.Name,
		Region:    w.Region,
		Size:      w.Size,
		Status:    w.Status,
		ProjectID: w.ProjectID,
		Tags:      w.Tags,
		CreatedAt: w.CreatedAt,
	}
	if w.Connection != nil {
		row.Host = w.Connection.Host
		row.Port = w.Connection.Port.String()
	}
	return row, err
}

type VectorDBBackupRow struct {
	ID        string
	CreatedAt string
	SizeGiB   float64
	Status    string
}

type vectorDBBackupWire struct {
	ID        string  `json:"id"`
	BackupID  string  `json:"backup_id"`
	CreatedAt string  `json:"created_at"`
	SizeGiB   float64 `json:"size_gib"`
	Status    string  `json:"status"`
}

func mapVectorDBBackup(raw json.RawMessage) (VectorDBBackupRow, error) {
	w, err := decode[vectorDBBackupWire](raw)
	return VectorDBBackupRow{
		ID:        firstNonEmpty(w.ID, w.BackupID),
		CreatedAt: w.CreatedAt,
		SizeGiB:   w.SizeGiB,
		Status:    w.Status,
	}, err
}

type RegionRow struct {
	Region             string
	InferenceURL       string
	ServesBatch        bool
	ServesInference    bool
	StreamInferenceURL string
}

type regionWire struct {
	Region             string `json:"region"`
	InferenceURL       string `json:"inference_url"`
	ServesBatch        bool   `json:"serves_batch"`
	ServesInference    bool   `json:"serves_inference"`
	StreamInferenceURL string `json:"stream_inference_url"`
}

func mapRegion(raw json.RawMessage) (RegionRow, error) {
	w, err := decode[regionWire](raw)
	return RegionRow(w), err
}

type AgentVersionRow struct {
	VersionHash      string
	ID               string
	Name             string
	CreatedAt        string
	CreatedByEmail   string
	CurrentlyApplied bool
	Instruction      string
	ModelName        string
	Trigger          string
}

type agentVersionWire struct {
	VersionHash      string      `json:"version_hash"`
	ID               json.Number `json:"id"`
	Name             string      `json:"name"`
	CreatedAt        string      `json:"created_at"`
	CreatedByEmail   string      `json:"created_by_email"`
	CurrentlyApplied bool        `json:"currently_applied"`
	Instruction      string      `json:"instruction"`
	ModelName        string      `json:"model_name"`
	Trigger          string      `json:"trigger"`
}

func mapAgentVersion(raw json.RawMessage) (AgentVersionRow, error) {
	w, err := decode[agentVersionWire](raw)
	return AgentVersionRow{
		VersionHash:      w.VersionHash,
		ID:               w.ID.String(),
		Name:             w.Name,
		CreatedAt:        w.CreatedAt,
		CreatedByEmail:   w.CreatedByEmail,
		CurrentlyApplied: w.CurrentlyApplied,
		Instruction:      w.Instruction,
		ModelName:        w.ModelName,
		Trigger:          w.Trigger,
	}, err
}

// IndexedDataSourceRow is the per-source progress of one indexing job.
type IndexedDataSourceRow struct {
	UUID              string
	Status            string
	StartedAt         string
	CompletedAt       string
	IndexedFileCount  int
	FailedItemCount   int
	TotalFileCount    int
	TotalBytes        string
	TotalBytesIndexed string
	RemovedItemCount  int
	SkippedItemCount  int
	ErrorMsg          string
}

type indexedDataSourceWire struct {
	DataSourceUUID    string      `json:"data_source_uuid"`
	Status            string      `json:"status"`
	StartedAt         string      `json:"started_at"`
	CompletedAt       string      `json:"completed_at"`
	IndexedFileCount  json.Number `json:"indexed_file_count"`
	FailedItemCount   json.Number `json:"failed_item_count"`
	TotalFileCount    json.Number `json:"total_file_count"`
	TotalBytes        json.Number `json:"total_bytes"`
	TotalBytesIndexed json.Number `json:"total_bytes_indexed"`
	RemovedItemCount  json.Number `json:"removed_item_count"`
	SkippedItemCount  json.Number `json:"skipped_item_count"`
	ErrorMsg          string      `json:"error_msg"`
}

func (w indexedDataSourceWire) row() IndexedDataSourceRow {
	return IndexedDataSourceRow{
		UUID:              w.DataSourceUUID,
		Status:            w.Status,
		StartedAt:         w.StartedAt,
		CompletedAt:       w.CompletedAt,
		IndexedFileCount:  numInt(w.IndexedFileCount),
		FailedItemCount:   numInt(w.FailedItemCount),
		TotalFileCount:    numInt(w.TotalFileCount),
		TotalBytes:        w.TotalBytes.String(),
		TotalBytesIndexed: w.TotalBytesIndexed.String(),
		RemovedItemCount:  numInt(w.RemovedItemCount),
		SkippedItemCount:  numInt(w.SkippedItemCount),
		ErrorMsg:          w.ErrorMsg,
	}
}

func numInt(n json.Number) int {
	v, err := n.Int64()
	if err != nil {
		return 0
	}
	return int(v)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
