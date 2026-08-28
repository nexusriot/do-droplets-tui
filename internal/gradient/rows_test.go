package gradient

import (
	"encoding/json"
	"testing"
)

func mustMap[T any](t *testing.T, mapper func(json.RawMessage) (T, error), value any) T {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshalling fixture: %v", err)
	}
	row, err := mapper(data)
	if err != nil {
		t.Fatalf("mapping: %v", err)
	}
	return row
}

func TestMapAgentFlattensNestedFields(t *testing.T) {
	row := mustMap(t, mapAgent, map[string]any{
		"uuid": "a1", "name": "bot", "region": "tor1",
		"model":           map[string]any{"uuid": "m1", "name": "llama"},
		"deployment":      map[string]any{"visibility": "public", "url": "https://x", "status": "RUNNING"},
		"knowledge_bases": []any{map[string]any{}, map[string]any{}},
		"functions":       []any{map[string]any{}},
		"workspace":       map[string]any{"uuid": "w1"},
	})
	if row.Model != "llama" || row.ModelUUID != "m1" {
		t.Errorf("model = %q/%q", row.Model, row.ModelUUID)
	}
	if row.Visibility != "public" || row.URL != "https://x" || row.DeploymentStatus != "RUNNING" {
		t.Errorf("deployment fields = %+v", row)
	}
	if row.KnowledgeBases != 2 || row.Functions != 1 || row.WorkspaceUUID != "w1" {
		t.Errorf("counts = %+v", row)
	}
}

func TestMapAgentFallsBackToModelUUID(t *testing.T) {
	// A model with no name still has to show something in the table.
	row := mustMap(t, mapAgent, map[string]any{
		"uuid": "a1", "model": map[string]any{"uuid": "m1"},
	})
	if row.Model != "m1" {
		t.Errorf("Model = %q, want the uuid as a fallback", row.Model)
	}
}

func TestMapAgentTolerateMissingNesting(t *testing.T) {
	row := mustMap(t, mapAgent, map[string]any{"uuid": "a1", "name": "bare"})
	if row.Model != "" || row.Visibility != "" || row.WorkspaceUUID != "" {
		t.Errorf("row = %+v", row)
	}
}

func TestMapDataSourceKinds(t *testing.T) {
	cases := []struct {
		fixture      map[string]any
		wantKind     string
		wantLocation string
	}{
		{map[string]any{"spaces_data_source": map[string]any{"bucket_name": "b", "item_path": "p"}}, "spaces", "b/p"},
		{map[string]any{"aws_data_source": map[string]any{"bucket_name": "b", "item_path": "p"}}, "aws-s3", "b/p"},
		{map[string]any{"web_crawler_data_source": map[string]any{"base_url": "https://x"}}, "web-crawler", "https://x"},
		{map[string]any{"dropbox_data_source": map[string]any{"folder": "/docs"}}, "dropbox", "/docs"},
		{map[string]any{"file_upload_data_source": map[string]any{"original_file_name": "a.pdf"}}, "file-upload", "a.pdf"},
		{map[string]any{}, "unknown", ""},
	}
	for _, tc := range cases {
		row := mustMap(t, mapDataSource, tc.fixture)
		if row.Kind != tc.wantKind || row.Location != tc.wantLocation {
			t.Errorf("%v -> %q/%q, want %q/%q", tc.fixture, row.Kind, row.Location, tc.wantKind, tc.wantLocation)
		}
	}
}

func TestMapModelVersionAndUploadDefault(t *testing.T) {
	row := mustMap(t, mapModel, map[string]any{
		"uuid": "m1", "name": "llama",
		"version":  map[string]any{"major": 3, "minor": 3, "patch": 1},
		"usecases": []any{"AGENT", "SERVERLESS"},
	})
	if row.Version != "3.3.1" {
		t.Errorf("Version = %q", row.Version)
	}
	if row.Usecases != "AGENT,SERVERLESS" {
		t.Errorf("Usecases = %q", row.Usecases)
	}
	// upload_complete absent means the model is usable, not unusable.
	if !row.UploadComplete {
		t.Error("a missing upload_complete should read as complete")
	}
	row = mustMap(t, mapModel, map[string]any{"uuid": "m2", "upload_complete": false})
	if row.UploadComplete {
		t.Error("an explicit false must be honoured")
	}
}

func TestMapRouterFallbackModelShapes(t *testing.T) {
	// The API returns fallback models as bare strings or as objects.
	row := mustMap(t, mapRouter, map[string]any{
		"uuid": "r1", "name": "router",
		"fallback_models": []any{"gpt", map[string]any{"name": "llama"}, map[string]any{"uuid": "u3"}},
		"regions":         []any{"tor1", "nyc3"},
		"policies":        []any{map[string]any{}},
	})
	if row.FallbackModels != "gpt,llama,u3" {
		t.Errorf("FallbackModels = %q", row.FallbackModels)
	}
	if row.Regions != "tor1,nyc3" || row.PolicyCount != 1 {
		t.Errorf("row = %+v", row)
	}
}

func TestMapVectorDBNumericPort(t *testing.T) {
	// The port arrives as a number, and the table wants a string.
	row := mustMap(t, mapVectorDB, map[string]any{
		"id": "v1", "name": "vectors",
		"connection": map[string]any{"host": "h", "port": 25060},
	})
	if row.Port != "25060" || row.Host != "h" {
		t.Errorf("row = %+v", row)
	}
}

func TestMapDedicatedCountsAcceleratorsAcrossDeployments(t *testing.T) {
	row := mustMap(t, mapDedicated, map[string]any{
		"id": "d1",
		"spec": map[string]any{
			"name": "infer", "region": "tor1", "enable_public_endpoint": true,
			"model_deployments": []any{
				map[string]any{"model_slug": "llama", "accelerators": []any{map[string]any{}, map[string]any{}}},
				map[string]any{"model_id": "gpt", "accelerators": []any{map[string]any{}}},
			},
		},
	})
	if row.Accelerators != 3 {
		t.Errorf("Accelerators = %d, want 3", row.Accelerators)
	}
	if row.Models != "llama,gpt" {
		t.Errorf("Models = %q", row.Models)
	}
	if row.PublicEndpoint != "yes" {
		t.Errorf("PublicEndpoint = %q", row.PublicEndpoint)
	}
}

func TestMapDedicatedUnsetPublicEndpoint(t *testing.T) {
	// Absent is distinct from false: the column shows a dash, not "no".
	row := mustMap(t, mapDedicated, map[string]any{"id": "d1", "spec": map[string]any{"name": "x"}})
	if row.PublicEndpoint != "-" {
		t.Errorf("PublicEndpoint = %q, want -", row.PublicEndpoint)
	}
}

func TestMapMetricPrefersMetricScopedNames(t *testing.T) {
	row := metricWire{MetricUUID: "mu", UUID: "u", MetricName: "correctness", Name: "other"}.row()
	if row.UUID != "mu" || row.Name != "correctness" {
		t.Errorf("row = %+v", row)
	}
	// Falls back when only the generic fields are present.
	row = metricWire{UUID: "u", Name: "other"}.row()
	if row.UUID != "u" || row.Name != "other" {
		t.Errorf("row = %+v", row)
	}
}

func TestMapIndexingJobStatusFallsBackToPhase(t *testing.T) {
	row := indexingJobWire{UUID: "j1", Phase: "BATCH_JOB_PHASE_RUNNING"}.row()
	if row.Status != "BATCH_JOB_PHASE_RUNNING" {
		t.Errorf("Status = %q", row.Status)
	}
	row = indexingJobWire{UUID: "j1", Phase: "P", Status: "S"}.row()
	if row.Status != "S" {
		t.Errorf("an explicit status must win, got %q", row.Status)
	}
}

func TestMapEvaluationRunPassStatus(t *testing.T) {
	yes, no := true, false
	if got := (evaluationRunWire{PassStatus: &yes}).row().PassStatus; got != "pass" {
		t.Errorf("got %q", got)
	}
	if got := (evaluationRunWire{PassStatus: &no}).row().PassStatus; got != "fail" {
		t.Errorf("got %q", got)
	}
	// A run still in flight has no verdict yet, which is not "fail".
	if got := (evaluationRunWire{}).row().PassStatus; got != "" {
		t.Errorf("got %q, want empty", got)
	}
}
