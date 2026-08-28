# Adding Functionality to do-droplets-tui

A practical guide to extending this DigitalOcean TUI. Read this before adding
a new action, screen, form, or tab.

## 1. Architecture in one minute

```
cmd/do-droplets-tui/main.go   entrypoint: load config, build clients, run Bubble Tea program
internal/config/config.go     JSON config file, named profiles, env override (DO_TOKEN)
internal/do/                  thin wrapper over godo (DigitalOcean SDK); the only place godo is touched
internal/gradient/            the Gradient AI control plane, over internal/do's transport
internal/inference/           the inference data planes (chat/messages/responses/agent/batch/…)
internal/spaces/              AWS SDK v2 S3 client for DO Spaces
internal/tui/model.go         the UI: Bubble Tea Model (state, Update, View)
internal/tui/browse.go        the declarative resource browser
internal/tui/panes*.go        one registry entry per resource
```

**There are two shapes of screen.** The original tabs each own a state, a
table, key handlers and a view function. Everything added since is *declared*
as a `pane` and rendered by the one implementation in `browse.go`. New
resources should almost always be panes — start at Recipe 0.

The app follows the **Elm Architecture** (Bubble Tea):

- `Model` holds all state.
- `Update(msg)` receives messages (`tea.Msg`) and returns a new `Model` + `tea.Cmd`.
- `View()` renders the current `Model` to a string.
- A `tea.Cmd` is a function that runs asynchronously (off the UI goroutine) and
  returns a `tea.Msg`. All network I/O happens inside `Cmd`s so the UI never blocks.

The `api` interface in `model.go` decouples the TUI from `do.Client`. The TUI
only ever calls methods on `api`; `do.Client` is the concrete implementation,
and `render_test.go` has a fake. The Gradient, inference and Spaces clients are
used concretely — several hundred methods each, and mirroring them as
interfaces would be pure ceremony.

## 2. The standard data flow for any action

Every user action follows the same loop:

```
key press
  -> updateXxx() handler sets state / builds a tea.Cmd
  -> Cmd runs network call in background (with context timeout)
  -> Cmd returns a *Msg (apiDoneMsg / apiErrMsg / xxxLoadedMsg)
  -> Update() handles the Msg: clears busy, updates state, logs op, refreshes
  -> View() re-renders
```

Mutating actions also go through a **confirm dialog** (`stateConfirm`) before
the `Cmd` runs.

## 3. Recipe 0 — Add a resource (the usual case)

A resource is a `pane`: data, not code. Everything below is optional except
`ID`, `Title`, `Columns` and `Load`.

1. **Client method** — in `internal/do/` (classic), `internal/gradient/`
   (Gradient AI) or `internal/inference/` (data plane). Keep the row struct
   flat and display-ready.

2. **Extend the `api` interface** if the call is a classic one — the other
   three clients are used concretely and need no declaration.

3. **Declare the pane** in the matching `internal/tui/panes_*.go`:

   ```go
   func widgetPane() pane {
       return pane{
           ID:     "widgets",
           Title:  "Widgets",
           Group:  "Infrastructure",   // omit for a child pane
           Hotkey: "W",                // must be unique; a test enforces it
           Columns: []table.Column{col("Name", 24), col("Status", 12)},
           Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
               rows, err := c.api.ListWidgets(ctx)
               if err != nil {
                   return paneData{}, err
               }
               var d paneData
               for _, r := range rows {
                   d.Rows = append(d.Rows, row(r.Name, r.Status))
                   d.Items = append(d.Items, paneItem{ID: r.ID, Name: r.Name})
               }
               return d, nil
           },
           Actions: []actionSpec{{
               Key: "d", Name: "Delete", NeedsSel: true,
               Confirm: func(sel paneItem, _ formValues) string {
                   return "Delete widget " + sel.Name + "?"
               },
               Run: func(ctx context.Context, c paneCtx, sel paneItem, _ formValues) (string, error) {
                   return "Deleted " + sel.Name, c.api.DeleteWidget(ctx, sel.ID)
               },
           }},
       }
   }
   ```

4. **Register it** in that file's `init()`. It appears in the index on `g`
   automatically.

Things the framework already does for you: filtering, sorting, CSV export,
the navigation stack, forms, confirm dialogs, the busy spinner, error
reporting and the ops log.

Rules the tests enforce:

- `Hotkey` is unique across every pane in the index.
- An action's `Key` must not be one of `esc r f s enter X`, which the browser
  handles first, and must not repeat within a pane.
- Every action either has a `Confirm` or is marked `ReadOnly`.
- `Child` must name a pane that exists.

**Passing context to a child pane.** `paneItem.Fields` carries whatever the
child needs — a parent uuid, a bucket name, a region. Read it back with
`sel.field("kb")`.

**Forms.** Give the action a `Form []fieldSpec`; the values arrive in `Run` as
`formValues`, with `get` (trimmed), `raw`, `list` (CSV) and `yes` (y/n)
accessors. `jsonField()` parses a field that carries JSON, including the
`@file.json` form.

**Clients that may be missing.** Set `Requires: "gradient" | "inference" |
"spaces"`; the pane then reports "not configured" instead of failing.

## 4. Recipe A — Add a new droplet action (e.g. "Power Cycle", "Rename")

This is the most common change. Example: add a **Power Cycle** action.

1. **Client method** — `internal/do/client.go`:
   ```go
   func (c *Client) PowerCycle(ctx context.Context, id int) error {
       _, _, err := c.godo.DropletActions.PowerCycle(ctx, id)
       return err
   }
   ```

2. **Extend the `api` interface** — `model.go`, the `api` interface block:
   ```go
   PowerCycle(context.Context, int) error
   ```

3. **Add an `actionKind`** — in the `const ( actPowerOn ... )` block:
   ```go
   actPowerCycle
   ```

4. **Map it to a label** — `actToString()`:
   ```go
   case actPowerCycle:
       return "droplet.powercycle"
   ```

5. **Add a key binding** — add a field to `keyMap`, set it in `defaultKeys()`,
   and (optionally) add it to `ShortHelp`/`FullHelp`:
   ```go
   PowerCycle key.Binding
   // in defaultKeys():
   PowerCycle: key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "power cycle")),
   ```
   Pick an unused key. Currently used: `1 2 l r c d enter esc o p s b K q y n`
   and `↑↓ j k tab`. Note `y`/`n` are reserved for the confirm dialog — choosing
   them for a list action is fine because the confirm screen handles keys
   separately, but avoid ambiguity.

6. **Wire the key in the handler** — `updateDroplets()` (and `updateDetails()`
   if it should work from the details screen too):
   ```go
   case key.Matches(k, m.keys.PowerCycle):
       m = m.confirmDropletAction(actPowerCycle, "Power Cycle", stateDroplets)
   ```

7. **Run the action when confirmed** — `updateConfirm()`, extend the
   `actPowerOn, actPowerOff, ...` case so it also matches `actPowerCycle`
   (it already dispatches via `runDropletActionCmd`).

8. **Execute the call** — `runDropletActionCmd()`, add a case to its `switch`:
   ```go
   case actPowerCycle:
       err = m.api.PowerCycle(ctx, id)
   ```

9. **Post-action behavior** — `apiDoneMsg` handler in `Update()`. Add
   `actPowerCycle` to the `actPowerOn, actPowerOff, ...` case so it returns to
   the list, and to the refresh `switch` so the droplet list reloads.

That is the full surface for a mutating droplet action: **9 spots**, all
mechanical. If you add many actions, consider whether the `apiDoneMsg`
switches should group by category instead of listing each constant.

## 5. Recipe B — Add a new column / field to an existing table

Example: show "Memory" in the droplet table.

1. `do.DropletRow` — add the field (`Memory int`).
2. `ListDroplets()` in client.go — populate it from `godo.Droplet`.
3. `NewModel()` — add a `table.Column` to `dCols`.
4. `toDropletTableRows()` — append the value to each `table.Row` (order must
   match the columns).

Column widths are fixed; keep the total under typical terminal width.

## 6. Recipe C — Add a whole new tab / screen

> Prefer Recipe 0. A pane gets filtering, sorting, export, forms and confirms
> for free; a hand-written tab gets none of them. Reach for this only when the
> screen is not a table — the AI playground is the one that earns it.


Example: a "Snapshots" tab.

1. **State** — add `stateSnapshots` to the `state` const block.
2. **Data type + client** — add `SnapshotRow` and `ListSnapshots()` in client.go,
   add `ListSnapshots` to the `api` interface.
3. **Message** — add `type snapshotsLoadedMsg struct{ rows []do.SnapshotRow }`.
4. **Model fields** — add `snapshotTable table.Model` and `snapshotRows []do.SnapshotRow`.
5. **Table init** — build the `table.Model` in `NewModel()`.
6. **Loader Cmd** — copy `refreshDropletsCmd()` as `refreshSnapshotsCmd()`.
7. **Key binding** — add a `TabSnapshots` binding (e.g. key `3`) and handle it
   in the "global tab switching" block of `Update()`.
8. **Update handler** — write `updateSnapshots()` and call it from the
   `switch m.st` block in `Update()`.
9. **Table passthrough** — add a `case stateSnapshots:` to the second
   `switch m.st` (table navigation) near the end of `Update()`.
10. **WindowSizeMsg** — add `m.snapshotTable.SetHeight(h)`.
11. **Message handler** — handle `snapshotsLoadedMsg` in `Update()`.
12. **View** — write `viewSnapshots()` and add a `case stateSnapshots:` to `View()`.
13. **Title** — update the title string in `View()` to advertise the new tab.

## 7. Recipe D — Add a field to the Create Droplet form

The form uses N `textinput.Model` fields plus an integer `focusDropletForm`
cursor cycled modulo N. To add a field:

1. Add the `textinput.Model` to the Model struct.
2. `initDropletCreateForm()` — create it with `newInput(...)`, set default.
3. **Bump the modulus** — `updateCreateDroplet()` uses `% 8`; change every
   `8` to `9` (the field count). This is the easy thing to forget.
4. `blurDropletForm()` — add `m.xxxIn.Blur()`.
5. `focusDropletOne()` — add a `case` for the new index.
6. The input-update `switch m.focusDropletForm` in `updateCreateDroplet()` —
   add a `case`.
7. `viewCreateDroplet()` — render `m.xxxIn.View()`.
8. `buildCreateDropletReq()` — read and validate the value, put it in the req.
9. `do.CreateDropletReq` + `CreateDroplet()` — carry the field into the godo call.

The hard-coded `% 8` is a known sharp edge — the field count lives in three
literals. If the form grows, replace the literal with a `const dropletFormFields = 9`.
The declarative forms in `browse.go` do not have this problem: their field
count comes from the `[]fieldSpec`.

## 8. Conventions to keep

- **No blocking I/O in `Update()` or `View()`.** Network calls go in a `tea.Cmd`
  with `context.WithTimeout`.
- **Set `m.busy = true`** when starting a Cmd; the Msg handler clears it.
  Note: `refresh*Cmd` etc. set `busy` on a value receiver — the visible effect
  comes from handlers also toggling it; keep that pattern consistent.
- **Every mutating action goes through `stateConfirm`** — never fire a
  delete/create/power Cmd directly from a list key handler.
- **Log every op** via `m.logOp(...)` so it shows in the Ops tab.
- **Errors** become `apiErrMsg`; the handler shows `m.errText` and logs.
- **godo is isolated** in `internal/do`. The TUI must not import `godo` for
  anything except the few exposed types (`*godo.Droplet`, `*godo.Networks`).
  Prefer adding a flat `do.XxxRow` struct over leaking godo types.

## 9. Build & test

```
make vet
make test
make test-race
make run
```

Tests live next to the code they cover:

- **Pure helpers** — rule and CSV parsing, row mapping, filtering, sorting, the
  AI parameter line.
- **HTTP clients** — `internal/inference` runs against `httptest` servers,
  including SSE streams and the three-hop batch submit; `internal/gradient`
  runs against a fake transport that records what was sent, which is how the
  "an untouched field is never sent" rules are pinned down.
- **Registry invariants** — `internal/tui/browse_test.go` asserts unique
  hotkeys, no action shadowed by a browser key, a `Child` that exists, and a
  confirm dialog in front of everything that mutates.
- **Whole-UI smoke** — `render_test.go` walks every state through `View()` and
  feeds a spread of keys through `Update()`, so a nil deref in a rarely-visited
  screen fails the build rather than the user.

To drive the real binary, run it in a pseudo-terminal and answer Bubble Tea's
startup probes (`OSC 11` for background colour, `CSI 6n` for cursor position) —
it will not paint until both are answered.

## 10. Quick checklist for a new pane action

- [ ] client method (`internal/do`, `internal/gradient` or `internal/inference`)
- [ ] `api` interface entry, if it is a classic DigitalOcean call
- [ ] `actionSpec` on the pane: `Key`, `Name`, `NeedsSel`, `Form`
- [ ] `Confirm` that says what will happen — or `ReadOnly: true` if it only reads
- [ ] `Run` returning a status string for the ops log
- [ ] a test for whatever parsing or validation it does

## 11. Quick checklist for a new mutating action on an original tab

- [ ] `do.Client` method
- [ ] `api` interface entry
- [ ] `actionKind` constant
- [ ] `actToString()` case
- [ ] `keyMap` field + `defaultKeys()` binding
- [ ] key wired in `updateDroplets()` / `updateDetails()`
- [ ] `updateConfirm()` dispatch
- [ ] `runDropletActionCmd()` (or a new Cmd) case
- [ ] `apiDoneMsg` handler: post-action state + refresh
- [ ] help text / legend updated
