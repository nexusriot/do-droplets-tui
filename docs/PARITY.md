# Parity with do-droplets-electron

Every function the Electron app exposes through its preload bridge, and where
it lives here. The Electron app's `docs/API.md` is the endpoint-level
reference; this is the map from that surface to this codebase.

The bridge groups on the left are the objects on `window.api` in
`do-droplets-electron/src/preload.js`: **266 IPC channels**, 131 classic and
135 Gradient AI.

This document is checked, not aspirational. Two tests hold it to account:

- `internal/gradient/parity_test.go` maps all 135 `gen:` channels to a method
  and fails on any that has none — and, in the other direction, on any exported
  method that no channel points at.
- `internal/tui/parity_test.go` does the same for the 131 classic channels,
  with a second table for the ones answered by the TUI itself or deliberately
  not mirrored.

## Classic control plane

| Electron | Here | Reached from |
|---|---|---|
| `config.get` / `save` | `internal/config` — `Load`, `Save` | the config file |
| `config.setProfile` / `addProfile` / `removeProfile` | `config.SetActiveProfile` / `AddProfile` / `RemoveProfile` | `--profile`, or edit the file |
| `ops.list` | session ops ring | `l` |
| `meta.regions` | `do.ListRegions` | index → `R` |
| `meta.sizes` | `do.ListSizes` | index → `z` |
| `meta.rateLimit` | `do.RateLimit` | reported on the Account tab |
| `meta.version` | `main.version`, stamped by the Makefile | `--version` |
| `actions.list` | `do.ListActions`, `do.GetAction` | index → `a` |
| `droplets.list` (+tag) | `do.ListDroplets`, `do.ListDropletsByTag` | `1`, and Tags → enter |
| `droplets.get` | `do.GetDroplet` | `1` → enter |
| `droplets.create` / `remove` | `do.CreateDroplet` / `DeleteDroplet` | `1` → `c` / `d` |
| `droplets.action` | `do.PowerOn` … `RebuildDroplet` | `1` → `o p s b`, details → `S E B M Y U I V W` |
| `droplets.bulk` | `runBulkDropletAction` | `1` → `B` |
| `droplets.metric` | `do.GetDropletMetric` (all 11 kinds) | details → `G`, `←`/`→`, `w` |
| `sshkeys.*` | `do.ListSSHKeys`, `CreateSSHKey`, `DeleteSSHKey` | index → `k` |
| `volumes.*` | `do.*Volume*` | `2` |
| `snapshots.*` | `do.ListAllSnapshots`, `DeleteSnapshot` | `3` |
| `reservedips.*` | `do.*ReservedIP*` | `4` |
| `firewalls.*` | `do.*Firewall*` | `5`; details → `a x` droplets, `c X` rules, `t T` tags |
| `loadbalancers.*` | `do.*LoadBalancer*` | index → `b` |
| `certificates.*` | `do.*Certificate*` | index → `c` |
| `tags.*` | `do.ListTags`, `CreateTag`, `DeleteTag`, `TagResources`, `UntagResources` | index → `t` |
| `projects.*` | `do.*Project*` | index → `p` |
| `databases.*` | `do.*Database*`, incl. the trusted-source set | index → `d` |
| `domains.*` | `do.*Domain*` | `6` |
| `account.get` / `balance` | `do.GetAccount` / `GetBalance` | `9` |
| `vpcs.*` | `do.*VPC*` | `0` |
| `images.*` | `do.List*Images`, `UpdateImage`, `TransferImage`, `ConvertImage`, `DeleteImage` | `i` |
| `alerts.*` | `do.*AlertPolicy*` | `m` |
| `spaces.keysList` / `keysCreate` / `keysRemove` | `do.ListSpacesKeys`, `CreateSpacesKey`, `DeleteSpacesKey` | index → `s` |
| `spaces.buckets` / `createBucket` / `removeBucket` | `spaces.ListBuckets`, `CreateBucket`, `DeleteBucket` | `7` |
| `spaces.objects` / `createFolder` / `removeObjects` | `spaces.ListLevel`, `CreateFolder`, `DeleteObjects` | `7` → enter |
| `spaces.upload` / `download` | `spaces.UploadFile` / `DownloadFile` | `7` → `U` / `W` |
| `exportFile` | `X` on any resource screen, writing CSV | every pane |

## Inference data planes

| Electron | Here | Reached from |
|---|---|---|
| `inference.chat` / `stream` | `inference.Chat` / `ChatStream` | `8`, surface `chat` |
| `inference.messages` / `messagesStream` | `inference.Messages` / `MessagesStream` | `8`, surface `messages` |
| `inference.responses` / `responsesStream` | `inference.Responses` / `ResponsesStream` | `8`, surface `responses` |
| `inference.agentChat` / `agentStream` | `inference.AgentChat` / `AgentChatStream` | `8`, surface `agent` |
| `inference.embeddings` | `inference.Embed` | `8`, surface `embeddings` |
| `inference.images` / `saveImages` | `inference.GenerateImages` / `SaveImages` | `8`, surface `images` |
| `inference.asyncInvoke` | `inference.AsyncInvoke` | `8`, surface `async-invoke` |
| `inference.models` | `inference.ListModels` | `8` → `r` |
| `batch.submit` | `inference.SubmitBatch` (declare → upload → create) | index → `B` → `c` |
| `batch.list` / `get` / `results` / `cancel` / `download` | `inference.ListBatches`, `GetBatch`, `GetBatchResults`, `CancelBatch`, `DownloadBatchFile` | index → `B` |

The Electron playground spreads the documented parameter set across a panel;
the TUI takes the same set as one `key=value` line. See the README.

## Gradient AI control plane

Every `gen:*` channel maps to a method on `internal/gradient.Client`. The
naming is mechanical — `gen:agentKeyRegenerate` → `RegenerateAgentAPIKey` — so
this table lists the groups rather than all 144 methods.

| Electron group | Here | Reached from |
|---|---|---|
| `gen.regions` | `ListRegions` | index → `q` |
| `gen.agent*` (26 channels) | `ListAgents` … `DetachKnowledgeBase` | index → `g` |
| `gen.model*`, `gen.router*` (15) | `ListModels` … `ListRouterTaskPresets` | index → `m C o P T y` |
| `gen.customModel*` (5) | `ListCustomModels` … `DeleteCustomModel` | index → `U` |
| `gen.kb*` (11) | `ListKnowledgeBases` … `UploadKnowledgeBaseFiles` | index → `n` |
| `gen.indexingJob*`, `gen.scheduledIndexing*` (9) | `ListIndexingJobs` … `DeleteScheduledIndexing` | index → `j` |
| `gen.providerKey*` (6) | `ListProviderKeys` … `ListProviderKeyAgents` | index → `i` |
| `gen.evalMetrics`, `gen.customMetric*` (5) | `ListEvaluationMetrics` … `DeleteCustomEvaluationMetric` | index → `M` |
| `gen.evalDataset*` (4) | `ListEvaluationDatasets` … `UploadEvaluationDataset` | index → `D` |
| `gen.evalTestCase*`, `gen.evalRun*` (9) | `ListEvaluationTestCases` … `GetEvaluationRunPromptResult` | index → `e` |
| `gen.modelEval*` (9) | `ListModelEvaluationRuns` … `DeleteModelEvaluationPreset` | index → `E S` |
| `gen.workspace*` (7) | `ListWorkspaces` … `ListWorkspaceTestCases` | index → `w` |
| `gen.oauthURL`, `gen.dropboxTokens` | `GetOAuthURL`, `CreateDropboxTokens` | index → `n` → enter → `O` |
| `gen.dedicated*` (13) | `ListDedicatedInferences` … `GetDedicatedGPUModelConfig` | index → `G Z` |
| `gen.vectorDB*` (11) | `ListVectorDatabases` … `GetVectorDatabaseCredentials` | index → `v` |

## Deliberately not mirrored

These are Electron- or desktop-specific and have no meaning in a terminal, or
are better served by the tools already on the machine:

| Electron | Why not |
|---|---|
| `shell.copy` | the terminal's own selection does this, without a clipboard dependency |
| `shell.openExternal` | URLs are printed; the terminal emulator makes them clickable |
| `shell.console` | the DigitalOcean web console is browser-only |
| `shell.ssh`, `ui.terminal_command` | you are already in a terminal — run `ssh` |
| `shell.showInFolder` | paths are printed instead |
| `update.check` / `download` / `install` | the binary is installed by `go install`, a `.deb`, or a package manager |
| `security.encrypt_tokens` | there is no Electron `safeStorage` equivalent to depend on; the config is written `0600` instead |
| `window.*` geometry | no window |
| right-click context menus | no pointer; the same actions are on keys |

Two more differ in shape rather than in capability:

- **Export** writes a timestamped CSV to the working directory and reports the
  path, rather than opening a save dialog. JSON export is not offered; the CSV
  covers the same rows.
- **Bulk selection** is a CSV of ids pre-filled from the cursor, rather than
  checkboxes.
