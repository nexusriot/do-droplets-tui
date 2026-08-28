package gradient

import (
	"reflect"
	"sort"
	"testing"
)

// The Electron app (do-droplets-electron) exposes the Gradient AI control
// plane through 135 IPC channels on `window.api.gen`. This table maps every
// one of them to the method here that covers it, so "parity with the Electron
// app" is a checked claim rather than a README sentence. docs/PARITY.md is the
// human-readable version.
//
// Regenerate the left-hand column with:
//
//	node -e 'const p=require("fs").readFileSync("src/preload.js","utf8");
//	  console.log([...new Set([...p.matchAll(/invoke\(.(gen:[a-zA-Z]+)./g)]
//	    .map(m=>m[1].slice(4)))].sort().join("\n"))'
var electronGenChannels = map[string]string{
	"regions": "ListRegions",

	"agents":               "ListAgents",
	"agentGet":             "GetAgent",
	"agentCreate":          "CreateAgent",
	"agentUpdate":          "UpdateAgent",
	"agentDelete":          "DeleteAgent",
	"agentVisibility":      "SetAgentVisibility",
	"agentUsage":           "GetAgentUsage",
	"agentVersions":        "ListAgentVersions",
	"agentRollback":        "RollbackAgentVersion",
	"agentChildren":        "ListChildAgents",
	"agentAttachChild":     "AttachChildAgent",
	"agentUpdateChild":     "UpdateChildAgent",
	"agentDetachChild":     "DetachChildAgent",
	"agentKeys":            "ListAgentAPIKeys",
	"agentKeyCreate":       "CreateAgentAPIKey",
	"agentKeyUpdate":       "UpdateAgentAPIKey",
	"agentKeyDelete":       "DeleteAgentAPIKey",
	"agentKeyRegenerate":   "RegenerateAgentAPIKey",
	"agentFunctionAdd":     "AddAgentFunction",
	"agentFunctionUpdate":  "UpdateAgentFunction",
	"agentFunctionDelete":  "DeleteAgentFunction",
	"agentGuardrailAttach": "AttachGuardrail",
	"agentGuardrailDetach": "DetachGuardrail",
	"agentKBAttachMany":    "AttachKnowledgeBases",
	"agentKBAttach":        "AttachKnowledgeBase",
	"agentKBDetach":        "DetachKnowledgeBase",

	"models":             "ListModels",
	"modelCatalog":       "ListModelCatalog",
	"modelCatalogGet":    "GetCatalogModel",
	"modelKeys":          "ListModelAPIKeys",
	"modelKeyCreate":     "CreateModelAPIKey",
	"modelKeyUpdate":     "UpdateModelAPIKey",
	"modelKeyDelete":     "DeleteModelAPIKey",
	"modelKeyRegenerate": "RegenerateModelAPIKey",
	"routers":            "ListModelRouters",
	"routerGet":          "GetModelRouter",
	"routerCreate":       "CreateModelRouter",
	"routerUpdate":       "UpdateModelRouter",
	"routerDelete":       "DeleteModelRouter",
	"routerPresets":      "ListRouterPresets",
	"routerTaskPresets":  "ListRouterTaskPresets",

	"customModels":        "ListCustomModels",
	"customModelGet":      "GetCustomModel",
	"customModelImport":   "ImportCustomModel",
	"customModelMetadata": "UpdateCustomModelMetadata",
	"customModelDelete":   "DeleteCustomModel",

	"knowledgeBases":     "ListKnowledgeBases",
	"kbGet":              "GetKnowledgeBase",
	"kbCreate":           "CreateKnowledgeBase",
	"kbUpdate":           "UpdateKnowledgeBase",
	"kbDelete":           "DeleteKnowledgeBase",
	"kbDataSources":      "ListDataSources",
	"kbDataSourceAdd":    "AddDataSource",
	"kbDataSourceUpdate": "UpdateDataSource",
	"kbDataSourceDelete": "DeleteDataSource",
	"kbIndexingJobs":     "ListKnowledgeBaseIndexingJobs",
	"kbUploadFiles":      "UploadKnowledgeBaseFiles",

	"indexingJobs":            "ListIndexingJobs",
	"indexingJobGet":          "GetIndexingJob",
	"indexingJobStart":        "StartIndexingJob",
	"indexingJobCancel":       "CancelIndexingJob",
	"indexingJobDataSources":  "ListIndexingJobDataSources",
	"indexingJobDetailsURL":   "GetIndexingJobDetailsURL",
	"scheduledIndexingCreate": "CreateScheduledIndexing",
	"scheduledIndexingGet":    "GetScheduledIndexing",
	"scheduledIndexingDelete": "DeleteScheduledIndexing",

	"providerKeys":      "ListProviderKeys",
	"providerKeyGet":    "GetProviderKey",
	"providerKeyCreate": "CreateProviderKey",
	"providerKeyUpdate": "UpdateProviderKey",
	"providerKeyDelete": "DeleteProviderKey",
	"providerKeyAgents": "ListProviderKeyAgents",

	"evalMetrics":        "ListEvaluationMetrics",
	"modelEvalMetrics":   "ListModelEvaluationMetrics",
	"customMetricCreate": "CreateCustomEvaluationMetric",
	"customMetricUpdate": "UpdateCustomEvaluationMetric",
	"customMetricDelete": "DeleteCustomEvaluationMetric",

	"evalDatasets":           "ListEvaluationDatasets",
	"evalDatasetDelete":      "DeleteEvaluationDataset",
	"evalDatasetDownloadURL": "GetEvaluationDatasetDownloadURL",
	"evalDatasetUpload":      "UploadEvaluationDataset",

	"evalTestCases":       "ListEvaluationTestCases",
	"evalTestCaseGet":     "GetEvaluationTestCase",
	"evalTestCaseCreate":  "CreateEvaluationTestCase",
	"evalTestCaseUpdate":  "UpdateEvaluationTestCase",
	"evalTestCaseRuns":    "ListTestCaseEvaluationRuns",
	"evalRunCreate":       "CreateEvaluationRun",
	"evalRunGet":          "GetEvaluationRun",
	"evalRunResults":      "GetEvaluationRunResults",
	"evalRunPromptResult": "GetEvaluationRunPromptResult",

	"modelEvalRuns":          "ListModelEvaluationRuns",
	"modelEvalRunGet":        "GetModelEvaluationRun",
	"modelEvalRunCreate":     "CreateModelEvaluationRun",
	"modelEvalRunUpdate":     "UpdateModelEvaluationRun",
	"modelEvalRunCancel":     "CancelModelEvaluationRun",
	"modelEvalRunDelete":     "DeleteModelEvaluationRun",
	"modelEvalRunResultsURL": "GetModelEvaluationRunResultsURL",
	"modelEvalPresets":       "ListModelEvaluationPresets",
	"modelEvalPresetGet":     "GetModelEvaluationPreset",
	"modelEvalPresetDelete":  "DeleteModelEvaluationPreset",

	"workspaces":          "ListWorkspaces",
	"workspaceGet":        "GetWorkspace",
	"workspaceCreate":     "CreateWorkspace",
	"workspaceUpdate":     "UpdateWorkspace",
	"workspaceDelete":     "DeleteWorkspace",
	"workspaceAgents":     "ListWorkspaceAgents",
	"workspaceMoveAgents": "MoveAgentsToWorkspace",
	"workspaceTestCases":  "ListWorkspaceTestCases",

	"oauthURL":      "GetOAuthURL",
	"dropboxTokens": "CreateDropboxTokens",

	"dedicated":               "ListDedicatedInferences",
	"dedicatedGet":            "GetDedicatedInference",
	"dedicatedCreate":         "CreateDedicatedInference",
	"dedicatedUpdate":         "UpdateDedicatedInference",
	"dedicatedDelete":         "DeleteDedicatedInference",
	"dedicatedAccelerators":   "ListDedicatedAccelerators",
	"dedicatedAcceleratorGet": "GetDedicatedAccelerator",
	"dedicatedCA":             "GetDedicatedCA",
	"dedicatedTokens":         "ListDedicatedTokens",
	"dedicatedTokenCreate":    "CreateDedicatedToken",
	"dedicatedTokenRevoke":    "RevokeDedicatedToken",
	"dedicatedSizes":          "ListDedicatedSizes",
	"dedicatedGPUConfig":      "GetDedicatedGPUModelConfig",

	"vectorDBs":             "ListVectorDatabases",
	"vectorDBGet":           "GetVectorDatabase",
	"vectorDBCreate":        "CreateVectorDatabase",
	"vectorDBUpdate":        "UpdateVectorDatabase",
	"vectorDBDelete":        "DeleteVectorDatabase",
	"vectorDBResize":        "ResizeVectorDatabase",
	"vectorDBTags":          "SetVectorDatabaseTags",
	"vectorDBBackups":       "ListVectorDatabaseBackups",
	"vectorDBRestoreStatus": "GetVectorDatabaseRestoreStatus",
	"vectorDBRestore":       "RestoreVectorDatabase",
	"vectorDBCredentials":   "GetVectorDatabaseCredentials",
}

func TestEveryElectronGenChannelHasAMethod(t *testing.T) {
	typ := reflect.TypeOf(&Client{})
	var missing []string
	for channel, method := range electronGenChannels {
		if _, ok := typ.MethodByName(method); !ok {
			missing = append(missing, channel+" -> "+method)
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Errorf("gen:%s has no corresponding method", m)
	}

	// The Electron bridge had 135 gen: channels at the time of the port. A
	// change in this count means the mapping above needs revisiting, not that
	// the test should be relaxed.
	if len(electronGenChannels) != 135 {
		t.Errorf("the mapping covers %d channels, expected 135", len(electronGenChannels))
	}
}

// The reverse direction: an exported method that no channel points at is
// either a helper this port added deliberately, or a sign that the mapping
// above has drifted.
func TestExtraMethodsAreDeliberate(t *testing.T) {
	// Helpers with no Electron counterpart: the Electron app does these in the
	// renderer or the main process rather than in its Gradient client.
	expectedExtras := map[string]string{
		"CreateDataSourcePresignedURLs":             "kbUploadFiles does this inline in main.js",
		"CreateEvaluationDataset":                   "evalDatasetUpload does this inline in main.js",
		"CreateEvaluationDatasetPresignedURLs":      "ditto",
		"CreateModelEvaluationDatasetPresignedURLs": "ditto",
	}

	covered := map[string]bool{}
	for _, method := range electronGenChannels {
		covered[method] = true
	}
	typ := reflect.TypeOf(&Client{})
	for i := 0; i < typ.NumMethod(); i++ {
		name := typ.Method(i).Name
		if covered[name] {
			continue
		}
		if _, ok := expectedExtras[name]; ok {
			continue
		}
		t.Errorf("exported method %s maps to no Electron channel — add it to the table or to expectedExtras", name)
	}
	// Keep the exemption list honest.
	for name := range expectedExtras {
		if _, ok := typ.MethodByName(name); !ok {
			t.Errorf("expectedExtras lists %s, which no longer exists", name)
		}
	}
}
