package gradient

import (
	"context"
	"encoding/json"
)

// ---- metrics -------------------------------------------------------------

func (c *Client) ListEvaluationMetrics(ctx context.Context) ([]MetricRow, error) {
	return c.metricsAt(ctx, genAI+"/evaluation_metrics", "metrics")
}

func (c *Client) ListModelEvaluationMetrics(ctx context.Context) ([]MetricRow, error) {
	return c.metricsAt(ctx, genAI+"/model_evaluation_metrics", "metrics", "model_evaluation_metrics")
}

func (c *Client) metricsAt(ctx context.Context, path string, keys ...string) ([]MetricRow, error) {
	var out map[string]json.RawMessage
	if err := c.get(ctx, path, &out); err != nil {
		return nil, err
	}
	for _, k := range keys {
		raw, ok := out[k]
		if !ok {
			continue
		}
		var wires []metricWire
		if err := json.Unmarshal(raw, &wires); err != nil {
			continue
		}
		rows := make([]MetricRow, 0, len(wires))
		for _, w := range wires {
			rows = append(rows, w.row())
		}
		return rows, nil
	}
	return nil, nil
}

func (c *Client) CreateCustomEvaluationMetric(ctx context.Context, fields map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := c.post(ctx, genAI+"/custom_evaluation_metrics", fields, &out); err != nil {
		return nil, err
	}
	return unwrap(out, "metric"), nil
}

func (c *Client) UpdateCustomEvaluationMetric(ctx context.Context, metricUUID string, fields map[string]any) error {
	return c.put(ctx, genAI+"/custom_evaluation_metrics/"+enc(metricUUID), fields, nil)
}

func (c *Client) DeleteCustomEvaluationMetric(ctx context.Context, metricUUID string) error {
	return c.del(ctx, genAI+"/custom_evaluation_metrics/"+enc(metricUUID))
}

// ---- datasets ------------------------------------------------------------

func (c *Client) ListEvaluationDatasets(ctx context.Context) ([]DatasetRow, error) {
	return listRows(ctx, c, genAI+"/evaluation_datasets", "evaluation_datasets", mapDataset)
}

// CreateEvaluationDataset registers a dataset from a file already uploaded via
// CreateEvaluationDatasetPresignedURLs.
func (c *Client) CreateEvaluationDataset(ctx context.Context, name string, fileUploadDataset any) (map[string]any, error) {
	b := body{}.setStr("name", name).setAny("file_upload_dataset", fileUploadDataset)
	var out map[string]any
	err := c.post(ctx, genAI+"/evaluation_datasets", b, &out)
	return out, err
}

func (c *Client) CreateEvaluationDatasetPresignedURLs(ctx context.Context, files []UploadFileSpec) ([]PresignedUpload, error) {
	return c.presignedURLs(ctx, genAI+"/evaluation_datasets/file_upload_presigned_urls", files)
}

func (c *Client) CreateModelEvaluationDatasetPresignedURLs(ctx context.Context, files []UploadFileSpec) ([]PresignedUpload, error) {
	return c.presignedURLs(ctx, genAI+"/model_evaluation/datasets/file_upload_presigned_urls", files)
}

func (c *Client) presignedURLs(ctx context.Context, path string, files []UploadFileSpec) ([]PresignedUpload, error) {
	var out struct {
		Uploads []PresignedUpload `json:"uploads"`
	}
	if err := c.post(ctx, path, map[string]any{"files": files}, &out); err != nil {
		return nil, err
	}
	return out.Uploads, nil
}

func (c *Client) DeleteEvaluationDataset(ctx context.Context, uuid string) error {
	return c.del(ctx, genAI+"/evaluation_datasets/"+enc(uuid))
}

func (c *Client) GetEvaluationDatasetDownloadURL(ctx context.Context, uuid string) (map[string]any, error) {
	var out map[string]any
	err := c.get(ctx, genAI+"/evaluation_datasets/"+enc(uuid)+"/download_url", &out)
	return out, err
}

// ---- test cases ----------------------------------------------------------

type CreateTestCaseReq struct {
	Name               string
	Description        string
	DatasetUUID        string
	WorkspaceUUID      string
	AgentWorkspaceName string
	Metrics            []string
	StarMetric         any
}

func (c *Client) ListEvaluationTestCases(ctx context.Context) ([]TestCaseRow, error) {
	return c.testCasesAt(ctx, genAI+"/evaluation_test_cases")
}

func (c *Client) testCasesAt(ctx context.Context, path string) ([]TestCaseRow, error) {
	var out struct {
		Cases []testCaseWire `json:"evaluation_test_cases"`
	}
	if err := c.get(ctx, path, &out); err != nil {
		return nil, err
	}
	rows := make([]TestCaseRow, 0, len(out.Cases))
	for _, w := range out.Cases {
		rows = append(rows, w.row())
	}
	return rows, nil
}

func (c *Client) GetEvaluationTestCase(ctx context.Context, uuid string) (*TestCaseRow, error) {
	var out struct {
		Case testCaseWire `json:"evaluation_test_case"`
	}
	if err := c.get(ctx, genAI+"/evaluation_test_cases/"+enc(uuid), &out); err != nil {
		return nil, err
	}
	row := out.Case.row()
	return &row, nil
}

func (c *Client) CreateEvaluationTestCase(ctx context.Context, r CreateTestCaseReq) (map[string]any, error) {
	b := body{}.
		setStr("name", r.Name).
		setStr("description", r.Description).
		setStr("dataset_uuid", r.DatasetUUID).
		setStr("workspace_uuid", r.WorkspaceUUID).
		setStr("agent_workspace_name", r.AgentWorkspaceName).
		setStrs("metrics", r.Metrics).
		setAny("star_metric", r.StarMetric)
	if _, ok := b["name"]; !ok {
		return nil, errRequired("test case name")
	}
	var out map[string]any
	err := c.post(ctx, genAI+"/evaluation_test_cases", b, &out)
	return out, err
}

func (c *Client) UpdateEvaluationTestCase(ctx context.Context, uuid string, fields map[string]any) error {
	return c.put(ctx, genAI+"/evaluation_test_cases/"+enc(uuid), fields, nil)
}

func (c *Client) ListTestCaseEvaluationRuns(ctx context.Context, uuid string) ([]EvaluationRunRow, error) {
	return c.evaluationRunsAt(ctx, genAI+"/evaluation_test_cases/"+enc(uuid)+"/evaluation_runs")
}

func (c *Client) evaluationRunsAt(ctx context.Context, path string) ([]EvaluationRunRow, error) {
	var out struct {
		Runs []evaluationRunWire `json:"evaluation_runs"`
	}
	if err := c.get(ctx, path, &out); err != nil {
		return nil, err
	}
	rows := make([]EvaluationRunRow, 0, len(out.Runs))
	for _, w := range out.Runs {
		rows = append(rows, w.row())
	}
	return rows, nil
}

// ---- evaluation runs -----------------------------------------------------

type CreateEvaluationRunReq struct {
	TestCaseUUID string
	RunName      string
	AgentUUIDs   []string
}

// CreateEvaluationRun runs a test case against one or more agents and returns
// the created run uuids.
func (c *Client) CreateEvaluationRun(ctx context.Context, r CreateEvaluationRunReq) ([]string, error) {
	b := body{}.
		setStr("test_case_uuid", r.TestCaseUUID).
		setStr("run_name", r.RunName).
		setStrs("agent_uuids", r.AgentUUIDs)
	var out struct {
		UUIDs []string `json:"evaluation_run_uuids"`
	}
	if err := c.post(ctx, genAI+"/evaluation_runs", b, &out); err != nil {
		return nil, err
	}
	return out.UUIDs, nil
}

func (c *Client) GetEvaluationRun(ctx context.Context, uuid string) (*EvaluationRunRow, error) {
	var out struct {
		Run evaluationRunWire `json:"evaluation_run"`
	}
	if err := c.get(ctx, genAI+"/evaluation_runs/"+enc(uuid), &out); err != nil {
		return nil, err
	}
	row := out.Run.row()
	return &row, nil
}

// PromptResultRow is one prompt's outcome inside an evaluation run.
type PromptResultRow struct {
	PromptID    string
	Input       string
	Output      string
	GroundTruth string
	PassStatus  string
	Metrics     string
}

type promptResultWire struct {
	PromptID           json.Number `json:"prompt_id"`
	InputQuery         string      `json:"input_query"`
	GeneratedOutput    string      `json:"generated_output"`
	GroundTruth        string      `json:"ground_truth"`
	PromptLevelMetrics []struct {
		MetricName  string   `json:"metric_name"`
		NumberValue *float64 `json:"number_value"`
		StringValue string   `json:"string_value"`
	} `json:"prompt_level_metric_results"`
}

func (c *Client) GetEvaluationRunResults(ctx context.Context, uuid string) ([]PromptResultRow, error) {
	var out struct {
		Prompts []promptResultWire `json:"prompts"`
	}
	if err := c.get(ctx, genAI+"/evaluation_runs/"+enc(uuid)+"/results", &out); err != nil {
		return nil, err
	}
	rows := make([]PromptResultRow, 0, len(out.Prompts))
	for _, p := range out.Prompts {
		rows = append(rows, p.row())
	}
	return rows, nil
}

func (w promptResultWire) row() PromptResultRow {
	row := PromptResultRow{
		PromptID:    w.PromptID.String(),
		Input:       w.InputQuery,
		Output:      w.GeneratedOutput,
		GroundTruth: w.GroundTruth,
	}
	parts := make([]string, 0, len(w.PromptLevelMetrics))
	for _, m := range w.PromptLevelMetrics {
		switch {
		case m.NumberValue != nil:
			parts = append(parts, m.MetricName+"="+formatFloat(*m.NumberValue))
		case m.StringValue != "":
			parts = append(parts, m.MetricName+"="+m.StringValue)
		}
	}
	row.Metrics = joinComma(parts)
	return row
}

func (c *Client) GetEvaluationRunPromptResult(ctx context.Context, uuid, promptID string) (map[string]any, error) {
	var out map[string]any
	err := c.get(ctx, genAI+"/evaluation_runs/"+enc(uuid)+"/results/"+enc(promptID), &out)
	return out, err
}

// ---- model evaluation runs / presets ------------------------------------

type CreateModelEvalRunReq struct {
	Name                     string
	DatasetUUID              string
	EvalPresetUUID           string
	CandidateModelUUID       string
	CandidateModelName       string
	CandidateModelSource     string
	JudgeModelUUID           string
	MetricUUIDs              []string
	CandidateInferenceConfig any
	SaveAsPreset             *bool
	PresetName               string
	PresetSaveSections       []string
}

func (c *Client) ListModelEvaluationRuns(ctx context.Context) ([]ModelEvalRunRow, error) {
	return listRows(ctx, c, genAI+"/model_evaluation_runs", "evaluation_runs", mapModelEvalRun)
}

func (c *Client) GetModelEvaluationRun(ctx context.Context, uuid string) (map[string]any, error) {
	return c.getLoose(ctx, genAI+"/model_evaluation_runs/"+enc(uuid), "evaluation_run")
}

func (c *Client) CreateModelEvaluationRun(ctx context.Context, r CreateModelEvalRunReq) (map[string]any, error) {
	b := body{}.
		setStr("name", r.Name).
		setStr("dataset_uuid", r.DatasetUUID).
		setStr("eval_preset_uuid", r.EvalPresetUUID).
		setStr("candidate_model_uuid", r.CandidateModelUUID).
		setStr("candidate_model_name", r.CandidateModelName).
		setStr("candidate_model_source", r.CandidateModelSource).
		setStr("judge_model_uuid", r.JudgeModelUUID).
		setStrs("metric_uuids", r.MetricUUIDs).
		setAny("candidate_inference_config", r.CandidateInferenceConfig).
		setStr("preset_name", r.PresetName).
		setStrs("preset_save_sections", r.PresetSaveSections).
		setBool("save_as_preset", r.SaveAsPreset)
	if _, ok := b["name"]; !ok {
		return nil, errRequired("run name")
	}
	var out map[string]any
	err := c.post(ctx, genAI+"/model_evaluation_runs", b, &out)
	return out, err
}

func (c *Client) UpdateModelEvaluationRun(ctx context.Context, uuid string, fields map[string]any) error {
	return c.patch(ctx, genAI+"/model_evaluation_runs/"+enc(uuid), fields, nil)
}

func (c *Client) CancelModelEvaluationRun(ctx context.Context, uuid string) error {
	return c.put(ctx, genAI+"/model_evaluation_runs/"+enc(uuid)+"/cancel",
		map[string]any{"eval_run_uuid": trim(uuid)}, nil)
}

func (c *Client) DeleteModelEvaluationRun(ctx context.Context, uuid string) error {
	return c.del(ctx, genAI+"/model_evaluation_runs/"+enc(uuid))
}

func (c *Client) GetModelEvaluationRunResultsURL(ctx context.Context, uuid string) (map[string]any, error) {
	var out map[string]any
	err := c.get(ctx, genAI+"/model_evaluation_runs/"+enc(uuid)+"/results/download_url", &out)
	return out, err
}

func (c *Client) ListModelEvaluationPresets(ctx context.Context) ([]ModelEvalPresetRow, error) {
	return listRows(ctx, c, genAI+"/model_evaluation_presets", "evaluation_presets", mapModelEvalPreset)
}

func (c *Client) GetModelEvaluationPreset(ctx context.Context, uuid string) (map[string]any, error) {
	return c.getLoose(ctx, genAI+"/model_evaluation_presets/"+enc(uuid), "evaluation_preset")
}

func (c *Client) DeleteModelEvaluationPreset(ctx context.Context, uuid string) error {
	return c.del(ctx, genAI+"/model_evaluation_presets/"+enc(uuid))
}
