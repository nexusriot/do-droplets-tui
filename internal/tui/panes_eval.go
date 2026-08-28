package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/table"

	"github.com/nexusriot/do-droplets-tui/internal/gradient"
)

// Evaluations: test cases run against agents, model-versus-judge runs, the
// datasets and metrics both use, and the workspaces that group them.

func init() {
	registerPanes(
		evalTestCasePane(), evalRunPane(), evalRunResultPane(),
		evalDatasetPane(), evalMetricPane(),
		modelEvalRunPane(), modelEvalPresetPane(),
		workspacePane(), workspaceAgentPane(), workspaceTestCasePane(),
	)
}

func evalTestCasePane() pane {
	return pane{
		ID:       "testcases",
		Title:    "Evaluation test cases",
		Group:    "Gradient AI",
		Hotkey:   "e",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 26), col("Dataset", 24), col("Metrics", 8),
			col("Star metric", 20), col("Runs", 6), col("Version", 8),
		},
		Child: "testcaseruns",
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListEvaluationTestCases(ctx)
			if err != nil {
				return paneData{}, err
			}
			return testCaseData(rows), nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "support-quality"},
					{Label: "Description", Placeholder: "optional"},
					{Label: "Dataset UUID", Placeholder: "from the Datasets pane"},
					{Label: "Workspace UUID", Placeholder: "optional"},
					{Label: "Metrics", Placeholder: "CSV of metric uuids"},
				},
				Confirm: func(_ paneItem, in formValues) string { return "Create test case " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					if _, err := c.gradient.CreateEvaluationTestCase(ctx, gradient.CreateTestCaseReq{
						Name:          in.get("Name"),
						Description:   in.get("Description"),
						DatasetUUID:   in.get("Dataset UUID"),
						WorkspaceUUID: in.get("Workspace UUID"),
						Metrics:       in.list("Metrics"),
					}); err != nil {
						return "", err
					}
					return "Created test case " + in.get("Name"), nil
				},
			},
			{
				Key: "e", Name: "Edit", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Name", Default: func(sel paneItem) string { return sel.Name }},
					{Label: "Description", Placeholder: "optional"},
					{Label: "Dataset UUID", Placeholder: "optional"},
				},
				Confirm: func(sel paneItem, _ formValues) string { return "Update test case " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					fields := map[string]any{}
					setIfChanged(fields, "name", in.get("Name"), sel.Name)
					if v := in.get("Description"); v != "" {
						fields["description"] = v
					}
					if v := in.get("Dataset UUID"); v != "" {
						fields["dataset_uuid"] = v
					}
					if len(fields) == 0 {
						return "Nothing changed", nil
					}
					return "Updated", c.gradient.UpdateEvaluationTestCase(ctx, sel.ID, fields)
				},
			},
			{
				Key: "R", Name: "Run", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Run name", Placeholder: "nightly"},
					{Label: "Agent UUIDs", Placeholder: "CSV — the agents to evaluate"},
				},
				Confirm: func(sel paneItem, in formValues) string {
					return "Run " + sel.Name + " against " + in.get("Agent UUIDs") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					uuids, err := c.gradient.CreateEvaluationRun(ctx, gradient.CreateEvaluationRunReq{
						TestCaseUUID: sel.ID,
						RunName:      in.get("Run name"),
						AgentUUIDs:   in.list("Agent UUIDs"),
					})
					if err != nil {
						return "", err
					}
					return fmt.Sprintf("Started %d run(s): %s", len(uuids), strings.Join(uuids, ",")), nil
				},
			},
		},
	}
}

func testCaseData(rows []gradient.TestCaseRow) paneData {
	var d paneData
	for _, r := range rows {
		d.Rows = append(d.Rows, row(r.Name, orDash(r.DatasetName), itoa(r.MetricCount),
			orDash(r.StarMetric), itoa(r.TotalRuns), itoa(r.Version)))
		d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name,
			Fields: map[string]string{"testcase": r.UUID, "testcase_name": r.Name}})
	}
	return d
}

func evalRunPane() pane {
	return pane{
		ID:       "testcaseruns",
		Title:    "Evaluation runs",
		Requires: "gradient",
		Columns: []table.Column{
			col("Run", 24), col("Agent", 24), col("Status", 14),
			col("Pass", 6), col("Star metric", 12), col("Finished", 22),
		},
		Child: "evalrunresults",
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.ListTestCaseEvaluationRuns(ctx, parent.field("testcase"))
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.AgentName, r.Status,
					orDash(r.PassStatus), orDash(r.StarMetricValue), r.FinishedAt))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name,
					Fields: map[string]string{"run": r.UUID}})
			}
			d.Note = "runs of " + parent.field("testcase_name")
			return d, nil
		},
	}
}

func evalRunResultPane() pane {
	return pane{
		ID:       "evalrunresults",
		Title:    "Prompt results",
		Requires: "gradient",
		Columns: []table.Column{
			col("Prompt", 8), col("Input", 34), col("Output", 34), col("Metrics", 28),
		},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.GetEvaluationRunResults(ctx, parent.field("run"))
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.PromptID, oneLine(r.Input, 34), oneLine(r.Output, 34), r.Metrics))
				d.Items = append(d.Items, paneItem{ID: r.PromptID, Name: "prompt " + r.PromptID,
					Fields: map[string]string{"run": parent.field("run")},
					Detail: fmt.Sprintf("Prompt: %s\n\nInput:\n%s\n\nOutput:\n%s\n\nGround truth:\n%s\n\nMetrics: %s",
						r.PromptID, r.Input, r.Output, orDash(r.GroundTruth), orDash(r.Metrics))})
			}
			d.Note = "per-prompt results for run " + shorten(parent.field("run"), 20)
			return d, nil
		},
	}
}

// oneLine flattens a multi-line value into a single table cell.
func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " ")), " ")
	return shorten(s, n)
}

func evalDatasetPane() pane {
	return pane{
		ID:       "evaldatasets",
		Title:    "Evaluation datasets",
		Group:    "Gradient AI",
		Hotkey:   "D",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 30), col("Rows", 8), col("Size", 12),
			col("Created by", 26), col("Created", 22),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListEvaluationDatasets(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, itoa(r.RowCount), r.FileSize, r.CreatedByEmail, r.CreatedAt))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name})
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "u", Name: "Upload",
				Form: []fieldSpec{
					{Label: "Local path", Placeholder: "/path/to/dataset.jsonl"},
					{Label: "Name", Placeholder: "blank = the file's own name"},
					{Label: "Kind", Placeholder: "agent | model"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Upload " + in.get("Local path") + " as an evaluation dataset?"
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					kind := in.get("Kind")
					if kind == "" {
						kind = "agent"
					}
					out, err := c.gradient.UploadEvaluationDataset(ctx, kind, in.get("Name"), in.get("Local path"))
					if err != nil {
						return "", err
					}
					return "Uploaded dataset " + firstString(out, "evaluation_dataset_uuid", "uuid", "name"), nil
				},
			},
			{
				Key: "w", Name: "Download URL", NeedsSel: true, ReadOnly: true,
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					out, err := c.gradient.GetEvaluationDatasetDownloadURL(ctx, sel.ID)
					if err != nil {
						return "", err
					}
					return strings.ReplaceAll(strings.TrimSpace(kvLines(out)), "\n", "  "), nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string { return "Delete dataset " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteEvaluationDataset(ctx, sel.ID)
				},
			},
		},
	}
}

func evalMetricPane() pane {
	return pane{
		ID:       "evalmetrics",
		Title:    "Evaluation metrics",
		Group:    "Gradient AI",
		Hotkey:   "M",
		Requires: "gradient",
		Columns: []table.Column{
			col("Kind", 8), col("Name", 30), col("Type", 18),
			col("Value type", 14), col("Range", 14), col("Inverted", 9),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			agentMetrics, err := c.gradient.ListEvaluationMetrics(ctx)
			if err != nil {
				return paneData{}, err
			}
			modelMetrics, err := c.gradient.ListModelEvaluationMetrics(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			add := func(kind string, rows []gradient.MetricRow) {
				for _, r := range rows {
					d.Rows = append(d.Rows, row(kind, r.Name, r.Type, r.ValueType,
						fmt.Sprintf("%g..%g", r.RangeMin, r.RangeMax), yesNo(r.Inverted)))
					d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name,
						Detail: fmt.Sprintf("UUID: %s\nName: %s\nKind: %s\nType: %s\nValue type: %s\nRange: %g..%g\nInverted: %s\n\n%s",
							r.UUID, r.Name, kind, r.Type, r.ValueType, r.RangeMin, r.RangeMax,
							yesNo(r.Inverted), r.Description)})
				}
			}
			add("agent", agentMetrics)
			add("model", modelMetrics)
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create custom",
				Form:    []fieldSpec{{Label: "Definition", Placeholder: `{"metric_name":"...","metric_type":"..."} or @file.json`}},
				Confirm: func(_ paneItem, _ formValues) string { return "Create this custom metric?" },
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					v, err := jsonField(in.get("Definition"))
					if err != nil {
						return "", err
					}
					fields, ok := v.(map[string]any)
					if !ok {
						return "", fmt.Errorf("the definition must be a JSON object")
					}
					out, err := c.gradient.CreateCustomEvaluationMetric(ctx, fields)
					if err != nil {
						return "", err
					}
					return "Created metric " + firstString(out, "metric_uuid", "uuid", "metric_name"), nil
				},
			},
			{
				Key: "e", Name: "Edit custom", NeedsSel: true,
				Form:    []fieldSpec{{Label: "Definition", Placeholder: "JSON object or @file.json"}},
				Confirm: func(sel paneItem, _ formValues) string { return "Update metric " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					v, err := jsonField(in.get("Definition"))
					if err != nil {
						return "", err
					}
					fields, ok := v.(map[string]any)
					if !ok {
						return "", fmt.Errorf("the definition must be a JSON object")
					}
					return "Updated", c.gradient.UpdateCustomEvaluationMetric(ctx, sel.ID, fields)
				},
			},
			{
				Key: "d", Name: "Delete custom", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete custom metric " + sel.Name + "?\nBuilt-in metrics cannot be deleted."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteCustomEvaluationMetric(ctx, sel.ID)
				},
			},
		},
	}
}

func modelEvalRunPane() pane {
	return pane{
		ID:       "modelevalruns",
		Title:    "Model evaluations",
		Group:    "Gradient AI",
		Hotkey:   "E",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 24), col("Status", 14), col("Candidate", 22),
			col("Judge", 22), col("Metrics", 8), col("Finished", 22),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListModelEvaluationRuns(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.Status, r.CandidateModel,
					r.JudgeModel, itoa(r.MetricCount), r.FinishedAt))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name})
			}
			return d, nil
		},
		Detail: func(ctx context.Context, c paneCtx, sel paneItem) (string, error) {
			out, err := c.gradient.GetModelEvaluationRun(ctx, sel.ID)
			if err != nil {
				return "", err
			}
			return kvLines(out), nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "opus-vs-sonnet"},
					{Label: "Dataset UUID", Placeholder: "from the Datasets pane"},
					{Label: "Candidate model UUID", Placeholder: "the model under test"},
					{Label: "Judge model UUID", Placeholder: "the model scoring it"},
					{Label: "Metric UUIDs", Placeholder: "CSV"},
					{Label: "Preset UUID", Placeholder: "optional; supplies dataset/judge/metrics"},
					{Label: "Save as preset", Placeholder: "y/n"},
					{Label: "Preset name", Placeholder: "only when saving a preset"},
				},
				Confirm: func(_ paneItem, in formValues) string {
					return "Start model evaluation " + in.get("Name") + "?"
				},
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					save := in.yes("Save as preset")
					out, err := c.gradient.CreateModelEvaluationRun(ctx, gradient.CreateModelEvalRunReq{
						Name:               in.get("Name"),
						DatasetUUID:        in.get("Dataset UUID"),
						EvalPresetUUID:     in.get("Preset UUID"),
						CandidateModelUUID: in.get("Candidate model UUID"),
						JudgeModelUUID:     in.get("Judge model UUID"),
						MetricUUIDs:        in.list("Metric UUIDs"),
						SaveAsPreset:       &save,
						PresetName:         in.get("Preset name"),
					})
					if err != nil {
						return "", err
					}
					return "Started " + firstString(out, "eval_run_uuid", "uuid", "name"), nil
				},
			},
			{
				Key: "x", Name: "Cancel", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string { return "Cancel run " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Cancelled", c.gradient.CancelModelEvaluationRun(ctx, sel.ID)
				},
			},
			{
				Key: "w", Name: "Results URL", NeedsSel: true, ReadOnly: true,
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					out, err := c.gradient.GetModelEvaluationRunResultsURL(ctx, sel.ID)
					if err != nil {
						return "", err
					}
					return strings.ReplaceAll(strings.TrimSpace(kvLines(out)), "\n", "  "), nil
				},
			},
			{
				Key: "e", Name: "Rename", NeedsSel: true,
				Form:    []fieldSpec{{Label: "Name", Default: func(sel paneItem) string { return sel.Name }}},
				Confirm: func(sel paneItem, in formValues) string { return "Rename run to " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					return "Renamed", c.gradient.UpdateModelEvaluationRun(ctx, sel.ID,
						map[string]any{"name": in.get("Name")})
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string { return "Delete model evaluation " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteModelEvaluationRun(ctx, sel.ID)
				},
			},
		},
	}
}

func modelEvalPresetPane() pane {
	return pane{
		ID:       "modelevalpresets",
		Title:    "Evaluation presets",
		Group:    "Gradient AI",
		Hotkey:   "S",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 28), col("Dataset", 38), col("Judge", 38), col("Metrics", 8), col("Created", 22),
		},
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListModelEvaluationPresets(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.DatasetUUID, r.JudgeModelUUID, itoa(r.MetricCount), r.CreatedAt))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name})
			}
			return d, nil
		},
		Detail: func(ctx context.Context, c paneCtx, sel paneItem) (string, error) {
			out, err := c.gradient.GetModelEvaluationPreset(ctx, sel.ID)
			if err != nil {
				return "", err
			}
			return kvLines(out), nil
		},
		Actions: []actionSpec{
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string { return "Delete preset " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteModelEvaluationPreset(ctx, sel.ID)
				},
			},
		},
	}
}

func workspacePane() pane {
	return pane{
		ID:       "workspaces",
		Title:    "Workspaces",
		Group:    "Gradient AI",
		Hotkey:   "w",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 26), col("Agents", 8), col("Test cases", 11),
			col("Created by", 26), col("Description", 30),
		},
		Child: "workspaceagents",
		Load: func(ctx context.Context, c paneCtx, _ paneItem) (paneData, error) {
			rows, err := c.gradient.ListWorkspaces(ctx)
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, itoa(r.AgentCount), itoa(r.EvaluationTestCaseCount),
					r.CreatedBy, r.Description))
				d.Items = append(d.Items, paneItem{ID: r.UUID, Name: r.Name,
					Fields: map[string]string{"workspace": r.UUID, "workspace_name": r.Name}})
			}
			return d, nil
		},
		Actions: []actionSpec{
			{
				Key: "c", Name: "Create",
				Form: []fieldSpec{
					{Label: "Name", Placeholder: "support"},
					{Label: "Description", Placeholder: "optional"},
					{Label: "Agent UUIDs", Placeholder: "CSV, optional"},
				},
				Confirm: func(_ paneItem, in formValues) string { return "Create workspace " + in.get("Name") + "?" },
				Run: func(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
					w, err := c.gradient.CreateWorkspace(ctx, gradient.CreateWorkspaceReq{
						Name:        in.get("Name"),
						Description: in.get("Description"),
						AgentUUIDs:  in.list("Agent UUIDs"),
					})
					if err != nil {
						return "", err
					}
					return "Created workspace " + w.Name, nil
				},
			},
			{
				Key: "e", Name: "Edit", NeedsSel: true,
				Form: []fieldSpec{
					{Label: "Name", Default: func(sel paneItem) string { return sel.Name }},
					{Label: "Description", Placeholder: "optional"},
				},
				Confirm: func(sel paneItem, _ formValues) string { return "Update workspace " + sel.Name + "?" },
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					fields := map[string]any{}
					setIfChanged(fields, "name", in.get("Name"), sel.Name)
					if v := in.get("Description"); v != "" {
						fields["description"] = v
					}
					if len(fields) == 0 {
						return "Nothing changed", nil
					}
					return "Updated", c.gradient.UpdateWorkspace(ctx, sel.ID, fields)
				},
			},
			{
				Key: "M", Name: "Move agents in", NeedsSel: true,
				Form: []fieldSpec{{Label: "Agent UUIDs", Placeholder: "CSV — an agent belongs to exactly one workspace"}},
				Confirm: func(sel paneItem, in formValues) string {
					return "Move agents " + in.get("Agent UUIDs") + " into " + sel.Name + "?"
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
					return "Agents moved", c.gradient.MoveAgentsToWorkspace(ctx, sel.ID, in.list("Agent UUIDs"))
				},
			},
			{
				Key: "T", Name: "Test cases", NeedsSel: true, ReadOnly: true,
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					rows, err := c.gradient.ListWorkspaceTestCases(ctx, sel.ID)
					if err != nil {
						return "", err
					}
					return fmt.Sprintf("%d test case(s) in %s", len(rows), sel.Name), nil
				},
			},
			{
				Key: "d", Name: "Delete", NeedsSel: true,
				Confirm: func(sel paneItem, _ formValues) string {
					return "Delete workspace " + sel.Name + "?\nIts agents must be moved out first."
				},
				Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
					return "Deleted " + sel.Name, c.gradient.DeleteWorkspace(ctx, sel.ID)
				},
			},
		},
	}
}

func workspaceAgentPane() pane {
	return pane{
		ID:       "workspaceagents",
		Title:    "Workspace agents",
		Requires: "gradient",
		Columns:  []table.Column{col("Name", 28), col("UUID", 38), col("Model", 22), col("Region", 8)},
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.ListWorkspaceAgents(ctx, parent.field("workspace"))
			if err != nil {
				return paneData{}, err
			}
			var d paneData
			for _, r := range rows {
				d.Rows = append(d.Rows, row(r.Name, r.UUID, r.Model, r.Region))
				item := agentItem(r)
				item.Fields["workspace"] = parent.field("workspace")
				item.Fields["workspace_name"] = parent.field("workspace_name")
				d.Items = append(d.Items, item)
			}
			d.Note = "agents in " + parent.field("workspace_name")
			return d, nil
		},
		Child: "workspacetestcases",
	}
}

func workspaceTestCasePane() pane {
	return pane{
		ID:       "workspacetestcases",
		Title:    "Workspace test cases",
		Requires: "gradient",
		Columns: []table.Column{
			col("Name", 26), col("Dataset", 24), col("Metrics", 8),
			col("Star metric", 20), col("Runs", 6), col("Version", 8),
		},
		Child: "testcaseruns",
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			rows, err := c.gradient.ListWorkspaceTestCases(ctx, parent.field("workspace"))
			if err != nil {
				return paneData{}, err
			}
			d := testCaseData(rows)
			d.Note = "test cases in " + parent.field("workspace_name")
			return d, nil
		},
	}
}
