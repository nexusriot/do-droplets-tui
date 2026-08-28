# do-droplets-tui

A terminal UI for managing a DigitalOcean account — droplets, volumes,
snapshots, reserved IPs, firewalls, load balancers, certificates, domains/DNS,
images, VPCs, projects, tags, managed databases, Spaces object storage,
monitoring alerts and metrics, account/billing, the account-wide activity feed,
and **the whole of Gradient AI**: agents, knowledge bases, models and routers,
evaluations, dedicated GPU inference, vector databases, workspaces, batch jobs,
and every serverless inference surface.

Single binary. Written in Go on top of [Bubble Tea](https://github.com/charmbracelet/bubbletea),
[bubbles](https://github.com/charmbracelet/bubbles), and
[lipgloss](https://github.com/charmbracelet/lipgloss).
Uses [`digitalocean/godo`](https://github.com/digitalocean/godo) for the classic
control plane, a small transport of its own for Gradient AI, the AWS SDK v2 S3
client for Spaces, and a hand-rolled HTTP client for the inference data planes.

This is the terminal counterpart of
[`do-droplets-electron`](https://github.com/nexusriot/do-droplets-electron) and
covers the same API surface; see [`docs/PARITY.md`](docs/PARITY.md) for the
function-by-function map.

---

## Features

### Tabs

Every tab has a key. The originals keep theirs; everything added since is
reached through the resource index on `g`, because there are more resources
than there are free keys.

| Key | Tab | What's there |
|---|---|---|
| `1` | **Droplets** | list, create, delete, power on/off, shutdown, reboot, **bulk actions**, details (with extended actions — see below) |
| `2` | **Volumes** | list, create, delete, attach/detach to droplets, resize, per-volume snapshots |
| `3` | **Snapshots** | all snapshots across the account; delete; `c` to launch a new droplet from one |
| `4` | **Reserved IPs** | list, create, delete, assign/unassign to droplets |
| `5` | **Firewalls** | list, view rules, create, delete, add/remove droplets, add rules |
| `6` | **Domains** | list, create, delete, list/create/delete DNS records |
| `7` | **Spaces** | bucket and object browser — folders, upload, download, bulk delete |
| `8` | **AI Playground** | every inference surface: chat, messages, responses, agent chat, embeddings, image generation, async invoke — the four conversational ones stream |
| `9` | **Account** | account info, droplet/volume/IP limits, balance with prepayment sign-correction |
| `0` | **VPCs** | list, create, delete (default VPC protected) |
| `i` | **Images** | user / distribution / application / tag-filter; rename / transfer / convert / launch-droplet-from |
| `m` | **Alert Policies** | list, create, delete monitoring alerts |
| `g` | **Resources** | the index below |
| `l` | **Ops log** | every mutating action this session has performed |

### The resource index (`g`)

One screen listing every additional resource, grouped and each on its own
letter. Press the letter to jump straight there, or `enter` on the row.

| Group | Key | Resource |
|---|---|---|
| Infrastructure | `b` | **Load Balancers** — create (forwarding-rule syntax), delete, details, add/remove droplets, add/remove forwarding rules |
| Infrastructure | `c` | **Certificates** — Let's Encrypt and custom (PEM), with expiry |
| Infrastructure | `d` | **Databases** — managed clusters: create, resize, destroy, connection details, trusted sources |
| Infrastructure | `t` | **Tags** — per-type counts, create, delete, tag/untag droplets and any other resource type, drill into the tagged droplets |
| Infrastructure | `u` | **Spaces buckets** — the object browser |
| Account | `a` | **Activity** — the account-wide `/v2/actions` history, with duration per action |
| Account | `p` | **Projects** — create, edit, delete; view and assign member resources by URN |
| Account | `R` | **Regions** — availability and features |
| Account | `z` | **Droplet sizes** — the full catalogue with prices and GPU info |
| Account | `k` | **SSH keys** — list, add, delete |
| Account | `s` | **Spaces keys** — access-key management with per-bucket grants |
| Gradient AI | `g` | **Agents** — create/edit/delete, knowledge bases, function routes, guardrails, child-agent routes, API keys, version history + rollback, usage, deployment visibility |
| Gradient AI | `n` | **Knowledge bases** — create/delete, five data-source kinds, local file upload, index now, indexing history, cron schedules |
| Gradient AI | `j` | **Indexing jobs** — account-wide job list, per-source progress, cancel, signed detail reports |
| Gradient AI | `m` | **Models** — what is available to run |
| Gradient AI | `C` | **Model catalog** — the full catalogue |
| Gradient AI | `o` | **Model routers** — create, edit, delete |
| Gradient AI | `P` `T` | **Router presets** and **task presets** |
| Gradient AI | `U` | **Custom models** — import from Hugging Face or Spaces, edit metadata, delete |
| Gradient AI | `y` | **Model access keys** — create, rename, regenerate, delete |
| Gradient AI | `i` | **Provider keys** — Anthropic and OpenAI keys, plus which agents use each |
| Gradient AI | `e` | **Evaluation test cases** — create, edit, run against agents, per-prompt results |
| Gradient AI | `D` | **Evaluation datasets** — upload a `.jsonl`, download, delete |
| Gradient AI | `M` | **Evaluation metrics** — built-in and custom |
| Gradient AI | `E` | **Model evaluations** — model-vs-judge runs, cancel, results |
| Gradient AI | `S` | **Evaluation presets** |
| Gradient AI | `w` | **Workspaces** — group agents, move membership, workspace test cases |
| Gradient AI | `G` | **Dedicated GPU** — deployments, accelerators, access tokens, CA certificate |
| Gradient AI | `Z` | **GPU sizes** — sizes and GPU config |
| Gradient AI | `v` | **Vector DBs** — create/resize/delete, admin credentials, backups and restore, tags |
| Gradient AI | `q` | **Gradient regions** — which regions serve inference and batch |
| Inference | `B` | **Batch jobs** — submit a `.jsonl` (declare → upload → create in one step), track, cancel, download results and errors |

### Every resource screen

- **Filter** (`f`) — space-separated terms are ANDed, a `-term` excludes.
- **Sort** (`s`) — cycles column, then direction, then back to unsorted;
  numerically where the data is numeric, with empty cells kept last.
- **Export** (`X`) — writes the filtered rows to a timestamped CSV in the
  working directory and reports the path.
- **Drill in** (`enter`) — into a child list, or a detail view.
- **Back** (`esc`) — pops one level; at the root it returns to Droplets.
- Every mutating action states what it will do and waits for `y`.

### Extended droplet actions (on **Droplets → details**)

Capital-letter keys so they never collide with text-input states:

| Key | Action |
|---|---|
| `S` | Snapshot droplet (prompts for name) |
| `E` | rEsize (form has `space` toggle for irreversible disk resize) |
| `B` | reBuild from image slug or ID |
| `M` | Modify (rename) |
| `Y` | power cYcle (hard reset) |
| `U` | toggle backUps on/off (auto-detected from current state) |
| `I` | enable IPv6 |
| `V` | enable priVate networking |
| `W` | passWord reset (email to account) |
| `G` | Graph metrics — `←`/`→` cycles all eleven metric kinds, `w` cycles the window (1h / 6h / 24h / 7d) |

### Bulk droplet actions

`B` on the **Droplets** list opens a form pre-filled with the row under the
cursor. Give it a CSV of ids and one of `power_on`, `power_off`, `shutdown`,
`reboot`, `power_cycle`, `enable_backups`, `disable_backups`, `enable_ipv6`,
`snapshot`, `tag` or `delete`. Failures are reported per droplet rather than
aborting the run, so you always know which ones landed.

### Extended firewall management (on **Firewalls** tab)

- `c` on the list → create-firewall form with CSV rule syntax (`tcp:22,tcp:80-90,udp:53,icmp:`); sources default to `0.0.0.0/0` and `::/0`
- `a` / `x` on details → droplet picker (space-to-toggle, enter-to-confirm) to add/remove droplets
- `c` on details → add a single inbound/outbound rule (`Ctrl+D` toggles direction)

### The AI playground (`8`)

Seven surfaces, cycled with `←`/`→` when no input has focus:

| Surface | Endpoint |
|---|---|
| `chat` | `/chat/completions`, OpenAI-compatible, streams |
| `messages` | `/messages`, Anthropic-shaped, streams |
| `responses` | `/responses`, streams |
| `agent` | a deployed agent on its own host and key, streams |
| `embeddings` | `/embeddings` — each prompt line is one input row |
| `images` | `/images/generations` — generated images are written to disk |
| `async-invoke` | `/async-invoke` for the fal image / audio / speech models |

A terminal has no room for a form field per documented parameter, so they go on
one line instead:

```
temperature=0.2 max_tokens=800 top_p=0.9 stop="END OF LINE" tools=@tools.json
```

`key=value` pairs, quoted values keep their spaces, and a `@path` value is read
from a file — which is how JSON blobs (`tools`, `thinking`, `logit_bias`,
`metadata`, `tool_choice`) get in. Anything you do not set is not sent, so an
untouched field never overrides a server-side default.

`S` toggles streaming, `[` and `]` pick the model, `C` clears the conversation,
`r` reloads the model list. The conversational surfaces keep history, so
follow-up turns carry context.

### Input safety

- `q` quits *only* in non-input states; `Ctrl+C` is the universal kill.  Typing a name like `qa-staging` no longer terminates the program.
- Form/input states are explicitly classified (`inTextInputState`) — global single-letter keys won't fire while you're typing.
- The resource browser is excluded from tab switching: its panes bind single letters of their own, and `esc` walks back out.

### Ops log

Every mutating action records `kind`, `target`, and `result` in a session-local ring (200 entries). Press `l` to view. Errors land there too, as do
one-shot secrets (a new Spaces key, a regenerated agent key) that the API
reveals exactly once.

---

## Install

### From source

```sh
go install github.com/nexusriot/do-droplets-tui/cmd/do-droplets-tui@latest
```

### Build

```sh
git clone https://github.com/nexusriot/do-droplets-tui
cd do-droplets-tui
make x86_64-static        # linux/amd64, fully static (CGO off)
# or:
make all                  # linux amd64+arm64+armv7, darwin amd64+arm64, windows amd64
make debs                 # .deb packages for amd64 / arm64 / armhf
make run                  # go run ./cmd/do-droplets-tui
```

`make help` lists every target.

---

## Configuration

The binary reads a JSON config. Config path resolution order (first match wins):

1. `--config <path>` — explicit flag, used as-is
2. `~/.config/do-droplets-tui/config.json` — local user profile (if file exists)
3. `/etc/do-droplets-tui/config.json` — system-wide default

The `DO_TOKEN` environment variable overrides the token from the config file
(handy for one-off runs or CI). `--profile <name>` selects a named account.

```jsonc
{
  "digitalocean": {
    "token": "dop_v1_..."
  },
  // Named accounts/teams. The active one's token is mirrored into
  // digitalocean.token, so the Electron app reading the same file follows the
  // same switch.
  "profiles": [
    { "name": "default", "token": "dop_v1_..." },
    { "name": "work",    "token": "dop_v1_..." }
  ],
  "active_profile": "default",
  "ui": {
    "default_region": "fra1",
    "default_size":   "s-1vcpu-1gb",
    "default_image":  "ubuntu-24-04-x64",
    "default_tags":   "dev,tui",
    "default_ipv6":   false,
    "ssh_user":       "root"
  },
  "spaces": {
    "access_key": "",
    "secret_key": "",
    "region":     "fra1"
  },
  "inference": {
    "model_access_key": "",
    "base_url":         ""
  },
  "gradient": {
    "agent_url": "",
    "agent_key": ""
  }
}
```

| Field | Required? | Notes |
|---|---|---|
| `digitalocean.token` | yes | DigitalOcean PAT. May also be supplied via `DO_TOKEN`. Also unlocks the whole Gradient AI control plane. |
| `profiles` / `active_profile` | optional | Named accounts. Adopted automatically from a bare `digitalocean.token`. |
| `ui.*` | optional | Defaults pre-fill the Create Droplet form. |
| `spaces.*` | optional | Without these, the Spaces panes show "not configured." |
| `inference.*` | optional | Without `model_access_key`, the AI tab and batch jobs show "not configured." `base_url` defaults to `https://inference.do-ai.run/v1`. |
| `gradient.*` | optional | The deployment URL and key of an agent, for the playground's `agent` surface. |

The config is written back at mode `0600`. Tokens are never logged and never
sent anywhere except DigitalOcean.

---

## Architecture

```
cmd/do-droplets-tui/main.go
  loads config, builds clients, runs Bubble Tea program

internal/config/config.go      JSON config, named profiles, DO_TOKEN override
internal/do/                   godo wrapper — the ONLY place godo is imported
   client.go                       droplets / volumes / SSH keys / volume snapshots
   resources.go                    snapshots, reserved IPs, firewalls (basic), domains
   account_vpcs_images_alerts.go   account, balance, VPCs, images, alert policies
   droplet_ext.go                  power-cycle, password-reset, ipv6, priv-net,
                                   backups, snapshot, resize, rename, rebuild,
                                   firewall create + rule/droplet mutations
   images_ext.go                   image list modes, update/transfer/convert, CPU metrics
   loadbalancers.go                load balancers + forwarding-rule parsing
   certificates.go tags.go projects.go databases.go
   meta.go                         regions, sizes, the action feed, SSH key writes
   metrics.go                      all eleven droplet metric kinds
   spaces_keys.go                  /v2/spaces/keys, over the raw transport
   raw.go                          generic v2 transport + pagination, lent to gradient
internal/gradient/             the Gradient AI control plane (/v2/gen-ai,
                               /v2/dedicated-inferences, /v2/vector-databases),
                               riding on internal/do's authenticated transport
internal/inference/            the inference data planes: chat / messages /
                               responses / agent (all streaming), embeddings,
                               images, async-invoke, batch jobs
internal/spaces/               AWS SDK v2 S3 client for DO Spaces
internal/tui/                  the UI; a single Bubble Tea Model
   model.go                        state enum, key map, msg routing, View dispatch
   browse.go                       the declarative resource browser
   panes*.go                       one registry entry per resource
   ai_tab.go                       the inference playground
   <resource>_tab.go               one file per original tab
```

### Two shapes of screen

The original tabs each own a state, a table, a set of key handlers and a view
function — roughly 250 lines per resource. That stopped scaling at about a
dozen resources.

Everything added since is **declared** instead. A `pane` in
[`browse.go`](internal/tui/browse.go) says how to load its rows, what columns
to show and which actions its rows accept; one implementation does the listing,
filtering, sorting, exporting, drilling-in, form-filling and confirming for all
of them. Adding a resource is a new entry in `panes_*.go` — not a new tab.

### Key seams

- `api` interface in [model.go](internal/tui/model.go) — the TUI never touches
  `godo` directly, and the tests stub it (see `render_test.go`).
- The Gradient, inference and Spaces clients are used concretely: between them
  they expose several hundred methods, and mirroring that as interfaces would
  be ceremony. They are nil when unconfigured, and a pane that needs one says
  so instead of failing every call.
- `stateConfirm` — every mutating action routes through a generic yes/no dialog
  before its `Cmd` fires. `TestPaneActionsConfirmBeforeMutating` enforces that
  for the declarative panes: an action either confirms or is marked `ReadOnly`.
- `inTextInputState(state)` — single-letter globals consult this so they don't
  fire mid-typing.

### Bubble Tea recap

- **`Model`** holds *all* state.
- **`Update(msg)`** receives messages and returns a new `Model` + `tea.Cmd`.
- **`View()`** renders the current `Model` to a string.
- **`tea.Cmd`s** run asynchronously off the UI goroutine. Every network call is
  wrapped in one so the UI never blocks. Streaming replies arrive on a channel
  the UI drains one delta per message.

See [`docs/ADDING_FEATURES.md`](docs/ADDING_FEATURES.md) for the recipe to add a
resource, action, column or tab.

---

## Development

```sh
make fmt          # gofmt
make vet          # go vet ./...
make test         # go test ./...
make test-race    # go test -race -count=1 ./...
make tidy         # go mod tidy
make run          # go run ./cmd/do-droplets-tui
```

Tests live next to the code they cover. The suite covers the pure helpers
(rule parsing, filtering, sorting, parameter lines, row mapping), the HTTP
clients against `httptest` servers (including SSE streams and the three-hop
batch submit), and the registry's own invariants — unique hotkeys, no action
shadowed by a browser key, and a confirm dialog in front of everything that
mutates. `render_test.go` walks every screen and every key to prove nothing
panics.

---

## Status & scope

Covers the same API surface as the Electron app: **252 of the 660 published
endpoints**, including all 159 Gradient AI endpoints. Still not exposed:

- Kubernetes (DOKS)
- App Platform
- Container Registry
- CDN endpoints
- Functions / Serverless
- Uptime Checks
- BillingHistory / Invoices
- Anything the DO API itself doesn't expose (web console only)

---

## Safety

- **Every** mutating action goes through a confirm dialog first, and says what
  it will do.
- The default firewall ("VPC default") refuses delete.
- Disk-resize warns about irreversibility; rebuild warns that all data is lost;
  making an agent public says what that means.
- Deleting a folder in Spaces enumerates it first; deleting "matching" objects
  refuses an empty substring rather than emptying the prefix.
- Tokens are never logged, never sent anywhere except DigitalOcean's API. The
  config is written at `0600`, and an existing file is tightened to it.
- `Ctrl+C` always exits; `q` only exits when not in a text-input state.

---

## License

MIT.
