package tui

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nexusriot/do-droplets-tui/internal/gradient"
	"github.com/nexusriot/do-droplets-tui/internal/inference"
	"github.com/nexusriot/do-droplets-tui/internal/spaces"
)

// The resource browser.
//
// The original tabs each own a state, a table, a set of key handlers and a
// view function. That is ~250 lines per resource, which stopped scaling once
// the app had to cover every load balancer, project, agent, knowledge base,
// evaluation and vector database the Electron app exposes.
//
// Everything added since is declared instead: a `pane` says how to load its
// rows, what columns to show and which actions its rows accept, and this file
// is the one implementation that lists, filters, sorts, exports, drills into
// children, runs forms and confirms destructive work. Adding a resource is a
// new entry in the registry in panes_*.go, not a new tab.

// paneCtx is what a pane's loaders and actions get to work with. The DO
// control plane stays behind the `api` interface so the Model remains
// testable with a fake; the other three clients are concrete because their
// surfaces are far too wide to mirror as interfaces, and are nil when the
// corresponding credentials are not configured.
type paneCtx struct {
	api       api
	gradient  *gradient.Client
	inference *inference.Client
	spaces    *spaces.Client
}

// paneItem is one row's identity plus whatever an action needs to act on it.
type paneItem struct {
	ID   string
	Name string
	// Fields carries extra values actions read (a region, a parent uuid, a
	// bucket name) without every pane needing its own struct.
	Fields map[string]string
	// Detail is the pre-rendered detail text when the list call already
	// fetched everything; panes with a Detail func override it.
	Detail string
}

func (p paneItem) field(name string) string {
	if p.Fields == nil {
		return ""
	}
	return p.Fields[name]
}

// paneData is one loaded page of a pane.
type paneData struct {
	Rows  []table.Row
	Items []paneItem
	Note  string
}

// fieldSpec is one input in an action's form.
type fieldSpec struct {
	Label       string
	Placeholder string
	// Default is evaluated against the selected row so an edit form can
	// pre-fill from it.
	Default func(sel paneItem) string
}

// formValues is a submitted form, indexed by field label.
type formValues map[string]string

func (f formValues) get(label string) string { return strings.TrimSpace(f[label]) }
func (f formValues) raw(label string) string { return f[label] }
func (f formValues) list(label string) []string {
	return inference.SplitCSV(f.get(label))
}
func (f formValues) yes(label string) bool {
	switch strings.ToLower(f.get(label)) {
	case "y", "yes", "true", "1", "on":
		return true
	}
	return false
}

// actionSpec is one key-bound operation on a pane.
type actionSpec struct {
	Key  string
	Name string
	// NeedsSel refuses to fire when the table is empty.
	NeedsSel bool
	// Form, when non-empty, collects input before running.
	Form []fieldSpec
	// ReadOnly marks an action that only fetches something. Everything else
	// must supply Confirm; TestPaneActionsConfirmBeforeMutating enforces it.
	ReadOnly bool
	// Confirm returns the yes/no prompt text, or "" to run straight away.
	Confirm func(sel paneItem, in formValues) string
	Run     func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error)
}

// pane is one browsable resource.
type pane struct {
	ID      string
	Title   string
	Hotkey  string // letter in the resource menu
	Group   string // menu grouping
	Columns []table.Column
	// Load fetches the rows. `parent` is the row that was opened to get here,
	// zero for a top-level pane.
	Load func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error)
	// Child is the pane id that Enter drills into.
	Child string
	// ChildFunc picks the child pane per row, for indexes like the resource
	// menu whose every row leads somewhere different.
	ChildFunc func(sel paneItem) string
	// Detail renders the selected row when there is no child pane.
	Detail func(ctx context.Context, c paneCtx, sel paneItem) (string, error)
	// Requires names the client this pane needs ("gradient", "inference",
	// "spaces"); the pane reports "not configured" instead of erroring.
	Requires string
	Actions  []actionSpec
}

// paneFrame is one level of the navigation stack.
type paneFrame struct {
	paneID  string
	parent  paneItem
	table   table.Model
	items   []paneItem
	rows    []table.Row // unfiltered
	note    string
	filter  string
	sortBy  int
	sortAsc bool
}

// ---- messages ------------------------------------------------------------

type paneLoadedMsg struct {
	paneID string
	depth  int
	data   paneData
}

type paneDetailMsg struct {
	title string
	text  string
}

// ---- entry points --------------------------------------------------------

// openPane pushes a pane onto the navigation stack and loads it.
func (m Model) openPane(id string, parent paneItem, cmds []tea.Cmd) (Model, []tea.Cmd) {
	p, ok := paneByID(id)
	if !ok {
		m.errText = "unknown pane: " + id
		return m, cmds
	}
	if msg := m.missingClient(p); msg != "" {
		m.errText = msg
		m.status = p.Title
		return m, cmds
	}
	t := table.New(
		table.WithColumns(p.Columns),
		table.WithFocused(true),
		table.WithHeight(max(8, m.height-11)),
	)
	m.paneStack = append(m.paneStack, paneFrame{
		paneID:  id,
		parent:  parent,
		table:   t,
		sortBy:  -1,
		sortAsc: true,
	})
	m.st = stateBrowse
	m.status = p.Title
	return m, append(cmds, m.loadPaneCmd(id, parent, len(m.paneStack)-1))
}

func (m Model) missingClient(p pane) string {
	switch p.Requires {
	case "gradient":
		if m.gradientClient == nil {
			return "Gradient AI is unavailable: no DigitalOcean token"
		}
	case "inference":
		if m.inferenceClient == nil {
			return "not configured: set inference.model_access_key in the config"
		}
	case "spaces":
		if m.spacesClient == nil {
			return "not configured: set spaces.access_key / secret_key in the config"
		}
	}
	return ""
}

func (m Model) paneCtx() paneCtx {
	return paneCtx{
		api:       m.api,
		gradient:  m.gradientClient,
		inference: m.inferenceClient,
		spaces:    m.spacesClient,
	}
}

func (m Model) loadPaneCmd(id string, parent paneItem, depth int) tea.Cmd {
	m.busy = true
	c := m.paneCtx()
	return func() tea.Msg {
		p, ok := paneByID(id)
		if !ok {
			return apiErrMsg{err: fmt.Errorf("unknown pane: %s", id)}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		data, err := p.Load(ctx, c, parent)
		if err != nil {
			return apiErrMsg{err: err}
		}
		return paneLoadedMsg{paneID: id, depth: depth, data: data}
	}
}

func (m Model) currentFrame() (paneFrame, bool) {
	if len(m.paneStack) == 0 {
		return paneFrame{}, false
	}
	return m.paneStack[len(m.paneStack)-1], true
}

func (m Model) currentPane() (pane, bool) {
	f, ok := m.currentFrame()
	if !ok {
		return pane{}, false
	}
	return paneByID(f.paneID)
}

func (m Model) currentPaneItem() (paneItem, bool) {
	f, ok := m.currentFrame()
	if !ok {
		return paneItem{}, false
	}
	i := f.table.Cursor()
	if i < 0 || i >= len(f.items) {
		return paneItem{}, false
	}
	return f.items[i], true
}

// applyPaneData installs a load result, preserving the frame's filter and sort.
func (m Model) applyPaneData(msg paneLoadedMsg) Model {
	if msg.depth < 0 || msg.depth >= len(m.paneStack) {
		return m
	}
	f := m.paneStack[msg.depth]
	if f.paneID != msg.paneID {
		return m
	}
	f.rows = msg.data.Rows
	f.items = msg.data.Items
	f.note = msg.data.Note
	m.paneStack[msg.depth] = applyView(f)
	return m
}

// applyView recomputes the visible rows from the frame's filter and sort.
func applyView(f paneFrame) paneFrame {
	rows := f.rows
	items := f.items
	if term := strings.TrimSpace(f.filter); term != "" {
		rows, items = filterRows(rows, items, term)
	}
	if f.sortBy >= 0 {
		rows, items = sortRows(rows, items, f.sortBy, f.sortAsc)
	}
	f.table.SetRows(rows)
	f.items = items
	// A shrinking result set can leave the cursor past the end.
	if f.table.Cursor() >= len(rows) {
		f.table.SetCursor(max(0, len(rows)-1))
	}
	return f
}

// filterRows keeps rows matching every space-separated term; a term prefixed
// with '-' excludes instead, mirroring the Electron filter box.
func filterRows(rows []table.Row, items []paneItem, filter string) ([]table.Row, []paneItem) {
	terms := strings.Fields(strings.ToLower(filter))
	outRows := make([]table.Row, 0, len(rows))
	outItems := make([]paneItem, 0, len(items))
	for i, row := range rows {
		hay := strings.ToLower(strings.Join(row, " "))
		keep := true
		for _, term := range terms {
			if negated := strings.HasPrefix(term, "-"); negated {
				if t := strings.TrimPrefix(term, "-"); t != "" && strings.Contains(hay, t) {
					keep = false
					break
				}
			} else if !strings.Contains(hay, term) {
				keep = false
				break
			}
		}
		if keep {
			outRows = append(outRows, row)
			if i < len(items) {
				outItems = append(outItems, items[i])
			}
		}
	}
	return outRows, outItems
}

// sortRows orders by one column, numerically when every non-empty cell parses
// as a number, and keeps empty cells last either way.
func sortRows(rows []table.Row, items []paneItem, col int, asc bool) ([]table.Row, []paneItem) {
	type pair struct {
		row  table.Row
		item paneItem
	}
	pairs := make([]pair, 0, len(rows))
	for i, r := range rows {
		p := pair{row: r}
		if i < len(items) {
			p.item = items[i]
		}
		pairs = append(pairs, p)
	}
	numeric := true
	for _, p := range pairs {
		cell := cellAt(p.row, col)
		if cell == "" {
			continue
		}
		if _, err := parseFloat(cell); err != nil {
			numeric = false
			break
		}
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		a, b := cellAt(pairs[i].row, col), cellAt(pairs[j].row, col)
		if a == "" || b == "" {
			// Empty cells sort last regardless of direction.
			return a != "" && b == ""
		}
		// Compare once and negate, so the comparator stays consistent when two
		// different strings compare equal — "1" and "1.0" under a numeric
		// sort, which an `!less && a != b` form would report as both-less-than.
		cmp := strings.Compare(a, b)
		if numeric {
			af, _ := parseFloat(a)
			bf, _ := parseFloat(b)
			switch {
			case af < bf:
				cmp = -1
			case af > bf:
				cmp = 1
			default:
				cmp = 0
			}
		}
		if asc {
			return cmp < 0
		}
		return cmp > 0
	})
	outRows := make([]table.Row, 0, len(pairs))
	outItems := make([]paneItem, 0, len(pairs))
	for _, p := range pairs {
		outRows = append(outRows, p.row)
		outItems = append(outItems, p.item)
	}
	return outRows, outItems
}

func cellAt(row table.Row, col int) string {
	if col < 0 || col >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[col])
}

func parseFloat(s string) (float64, error) {
	var f float64
	_, err := fmt.Sscanf(strings.TrimSpace(s), "%g", &f)
	return f, err
}

// ---- update --------------------------------------------------------------

func (m Model) updateBrowse(k tea.KeyMsg, cmds []tea.Cmd) (Model, []tea.Cmd) {
	f, ok := m.currentFrame()
	if !ok {
		m.st = stateDroplets
		return m, cmds
	}
	p, ok := paneByID(f.paneID)
	if !ok {
		m.paneStack = m.paneStack[:len(m.paneStack)-1]
		return m, cmds
	}
	depth := len(m.paneStack) - 1

	switch k.String() {
	case "esc":
		m.paneStack = m.paneStack[:depth]
		if len(m.paneStack) == 0 {
			m.st = stateDroplets
			m.status = "Droplets"
		} else {
			if cur, ok := m.currentPane(); ok {
				m.status = cur.Title
			}
		}
		return m, cmds
	case "r":
		return m, append(cmds, m.loadPaneCmd(f.paneID, f.parent, depth))
	case "f":
		m.filterIn = newInput("Filter", "terms ANDed, -term excludes")
		m.filterIn.SetValue(f.filter)
		m.filterIn.Focus()
		m.st = stateBrowseFilter
		return m, cmds
	case "s":
		// Cycle the sort column, then its direction, then back to unsorted.
		fr := m.paneStack[depth]
		switch {
		case fr.sortBy < 0:
			fr.sortBy, fr.sortAsc = 0, true
		case fr.sortAsc:
			fr.sortAsc = false
		case fr.sortBy < len(p.Columns)-1:
			fr.sortBy, fr.sortAsc = fr.sortBy+1, true
		default:
			fr.sortBy, fr.sortAsc = -1, true
		}
		m.paneStack[depth] = applyView(fr)
		m.status = sortStatus(p, m.paneStack[depth])
		return m, cmds
	case "X":
		path, err := exportCSV(p, m.paneStack[depth])
		if err != nil {
			m.errText = err.Error()
		} else {
			m.status = "Exported to " + path
			m.logOp("export.csv", p.ID, path)
		}
		return m, cmds
	case "enter":
		sel, has := m.currentPaneItem()
		if !has {
			return m, cmds
		}
		child := p.Child
		if p.ChildFunc != nil {
			child = p.ChildFunc(sel)
		}
		if child != "" {
			return m.openPane(child, sel, cmds)
		}
		if p.Detail != nil {
			return m, append(cmds, m.paneDetailCmd(p, sel))
		}
		if sel.Detail != "" {
			m.detailTitle = p.Title + ": " + sel.Name
			m.detailText = sel.Detail
			m.st = stateBrowseDetail
		}
		return m, cmds
	}

	// In the index, a resource's own letter jumps straight to it.
	if f.paneID == paneMenu {
		if id, ok := paneByHotkey(k.String()); ok {
			return m.openPane(id, paneItem{}, cmds)
		}
	}

	// Pane-specific actions.
	for _, a := range p.Actions {
		if k.String() != a.Key {
			continue
		}
		sel, has := m.currentPaneItem()
		if a.NeedsSel && !has {
			m.errText = "select a row first"
			return m, cmds
		}
		return m.beginPaneAction(p, a, sel, cmds)
	}
	return m, cmds
}

func sortStatus(p pane, f paneFrame) string {
	if f.sortBy < 0 {
		return p.Title + " — unsorted"
	}
	dir := "asc"
	if !f.sortAsc {
		dir = "desc"
	}
	return fmt.Sprintf("%s — sorted by %s (%s)", p.Title, p.Columns[f.sortBy].Title, dir)
}

// beginPaneAction routes an action through its form and confirm dialog before
// it can fire.
func (m Model) beginPaneAction(p pane, a actionSpec, sel paneItem, cmds []tea.Cmd) (Model, []tea.Cmd) {
	return m.beginAction(p.ID, a, sel, stateBrowse, cmds)
}

// beginAction is the same flow reachable from the original tabs, which are not
// panes: `returnTo` is the screen the form and its confirm dialog come back to.
func (m Model) beginAction(paneID string, a actionSpec, sel paneItem, returnTo state, cmds []tea.Cmd) (Model, []tea.Cmd) {
	m.pendingPane = paneID
	m.pendingAction = a
	m.pendingSel = sel
	m.pendingReturn = returnTo
	if len(a.Form) > 0 {
		m.formInputs = nil
		m.formLabels = nil
		for i, spec := range a.Form {
			in := newInput(spec.Label, spec.Placeholder)
			if spec.Default != nil {
				in.SetValue(spec.Default(sel))
			}
			if i == 0 {
				in.Focus()
			}
			m.formInputs = append(m.formInputs, in)
			m.formLabels = append(m.formLabels, spec.Label)
		}
		m.formFocus = 0
		m.formTitle = a.Name
		m.st = stateBrowseForm
		return m, cmds
	}
	return m.confirmOrRunPaneAction(cmds)
}

func (m Model) collectForm() formValues {
	in := formValues{}
	for i, label := range m.formLabels {
		if i < len(m.formInputs) {
			in[label] = m.formInputs[i].Value()
		}
	}
	return in
}

func (m Model) confirmOrRunPaneAction(cmds []tea.Cmd) (Model, []tea.Cmd) {
	in := m.collectForm()
	if m.pendingAction.Confirm != nil {
		if text := m.pendingAction.Confirm(m.pendingSel, in); text != "" {
			m.pendingAct = actPaneAction
			m.confirmReturn = m.pendingReturn
			m.confirmText = text
			m.st = stateConfirm
			return m, cmds
		}
	}
	m.st = m.pendingReturn
	return m, append(cmds, m.runPaneActionCmd())
}

// runPaneActionCmd fires the pending action and reloads the pane behind it.
func (m Model) runPaneActionCmd() tea.Cmd {
	m.busy = true
	a := m.pendingAction
	sel := m.pendingSel
	in := m.collectForm()
	c := m.paneCtx()
	paneID := m.pendingPane
	target := paneID + ":" + sel.ID
	m.logOp(paneID+"."+strings.ToLower(strings.ReplaceAll(a.Name, " ", "_")), target, "requested")

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		status, err := a.Run(ctx, c, sel, in)
		if err != nil {
			return apiErrMsg{err: err}
		}
		if status == "" {
			status = "ok"
		}
		return apiDoneMsg{act: actPaneAction, status: status, target: target}
	}
}

func (m Model) paneDetailCmd(p pane, sel paneItem) tea.Cmd {
	m.busy = true
	c := m.paneCtx()
	title := p.Title + ": " + sel.Name
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		text, err := p.Detail(ctx, c, sel)
		if err != nil {
			return apiErrMsg{err: err}
		}
		return paneDetailMsg{title: title, text: text}
	}
}

func (m Model) updateBrowseForm(k tea.KeyMsg, cmds []tea.Cmd) (Model, []tea.Cmd) {
	switch k.String() {
	case "esc":
		m.st = m.pendingReturn
		return m, cmds
	case "tab", "down":
		m = m.moveFormFocus(1)
		return m, cmds
	case "shift+tab", "up":
		m = m.moveFormFocus(-1)
		return m, cmds
	case "enter":
		return m.confirmOrRunPaneAction(cmds)
	}
	var cmd tea.Cmd
	if m.formFocus < len(m.formInputs) {
		m.formInputs[m.formFocus], cmd = m.formInputs[m.formFocus].Update(k)
		cmds = append(cmds, cmd)
	}
	return m, cmds
}

func (m Model) moveFormFocus(delta int) Model {
	if len(m.formInputs) == 0 {
		return m
	}
	m.formInputs[m.formFocus].Blur()
	m.formFocus = (m.formFocus + delta + len(m.formInputs)) % len(m.formInputs)
	m.formInputs[m.formFocus].Focus()
	return m
}

func (m Model) updateBrowseFilter(k tea.KeyMsg, cmds []tea.Cmd) (Model, []tea.Cmd) {
	switch k.String() {
	case "esc":
		m.st = stateBrowse
		return m, cmds
	case "enter":
		if depth := len(m.paneStack) - 1; depth >= 0 {
			f := m.paneStack[depth]
			f.filter = strings.TrimSpace(m.filterIn.Value())
			m.paneStack[depth] = applyView(f)
			m.status = filterStatus(m.paneStack[depth])
		}
		m.st = stateBrowse
		return m, cmds
	}
	var cmd tea.Cmd
	m.filterIn, cmd = m.filterIn.Update(k)
	return m, append(cmds, cmd)
}

func filterStatus(f paneFrame) string {
	if f.filter == "" {
		return fmt.Sprintf("%d row(s)", len(f.table.Rows()))
	}
	return fmt.Sprintf("%d of %d row(s) match %q", len(f.table.Rows()), len(f.rows), f.filter)
}

func (m Model) updateBrowseDetail(k tea.KeyMsg, cmds []tea.Cmd) (Model, []tea.Cmd) {
	if k.String() == "esc" || k.String() == "q" {
		m.st = stateBrowse
	}
	return m, cmds
}

// ---- views ---------------------------------------------------------------

func (m Model) viewBrowse() string {
	f, ok := m.currentFrame()
	if !ok {
		return "no pane\n" + m.footer()
	}
	p, _ := paneByID(f.paneID)

	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(m.paneBreadcrumb()) + "\n")
	if f.note != "" {
		b.WriteString(lipgloss.NewStyle().Faint(true).Render(f.note) + "\n")
	}
	if f.filter != "" {
		b.WriteString(lipgloss.NewStyle().Faint(true).Render("filter: "+f.filter) + "\n")
	}
	b.WriteString(f.table.View() + "\n")
	if len(f.table.Rows()) == 0 {
		b.WriteString(lipgloss.NewStyle().Faint(true).Render("(empty)") + "\n")
	}
	b.WriteString(lipgloss.NewStyle().Faint(true).Render(paneLegend(p)) + "\n")
	return b.String() + m.footer()
}

func (m Model) paneBreadcrumb() string {
	parts := make([]string, 0, len(m.paneStack))
	for _, f := range m.paneStack {
		p, _ := paneByID(f.paneID)
		title := p.Title
		if f.parent.Name != "" {
			title += " (" + f.parent.Name + ")"
		}
		parts = append(parts, title)
	}
	return strings.Join(parts, " > ")
}

func paneLegend(p pane) string {
	parts := []string{"esc back", "r refresh", "f filter", "s sort", "X export"}
	if p.Child != "" || p.ChildFunc != nil {
		parts = append(parts, "enter open")
	} else if p.Detail != nil {
		parts = append(parts, "enter details")
	}
	for _, a := range p.Actions {
		parts = append(parts, a.Key+" "+strings.ToLower(a.Name))
	}
	return "Keys: " + strings.Join(parts, " | ")
}

func (m Model) viewBrowseForm() string {
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Render(m.formTitle) + "\n\n")
	b.WriteString(lipgloss.NewStyle().Faint(true).Render("Tab/Shift+Tab move | Enter submit | Esc cancel") + "\n\n")
	for _, in := range m.formInputs {
		b.WriteString(in.View() + "\n")
	}
	return b.String()
}

func (m Model) viewBrowseFilter() string {
	return lipgloss.NewStyle().Bold(true).Render("Filter rows") + "\n\n" +
		m.filterIn.View() + "\n\n" +
		lipgloss.NewStyle().Faint(true).Render("Enter apply (empty clears) | Esc cancel")
}

func (m Model) viewBrowseDetail() string {
	body := m.detailText
	// Keep the detail inside the window so the table behind it is reachable.
	if lines := strings.Split(body, "\n"); m.height > 8 && len(lines) > m.height-8 {
		body = strings.Join(lines[:m.height-8], "\n") + "\n…"
	}
	return lipgloss.NewStyle().Bold(true).Render(m.detailTitle) + "\n\n" +
		body + "\n\n" +
		lipgloss.NewStyle().Faint(true).Render("esc back")
}

// ---- export --------------------------------------------------------------

// exportCSV writes the pane's visible rows next to the working directory. The
// Electron app offers a save dialog; a terminal app writes a predictable name
// and reports the path.
func exportCSV(p pane, f paneFrame) (string, error) {
	name := fmt.Sprintf("do-%s-%s.csv", p.ID, time.Now().Format("20060102-150405"))
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	defer file.Close()

	w := csv.NewWriter(file)
	header := make([]string, 0, len(p.Columns))
	for _, c := range p.Columns {
		header = append(header, c.Title)
	}
	if err := w.Write(header); err != nil {
		return "", err
	}
	for _, row := range f.table.Rows() {
		if err := w.Write(row); err != nil {
			return "", err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	abs, err := os.Getwd()
	if err != nil {
		return name, nil
	}
	return abs + string(os.PathSeparator) + name, nil
}

// ---- shared helpers for pane definitions ---------------------------------

func row(cells ...string) table.Row { return table.Row(cells) }

func col(title string, width int) table.Column {
	return table.Column{Title: title, Width: width}
}

func itoa(i int) string { return fmt.Sprintf("%d", i) }

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// shorten trims a long identifier down for a narrow column.
func shorten(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 1 {
		return s[:n]
	}
	return s[:n-1] + "…"
}

// kvLines renders a map as sorted "key: value" lines for a detail view.
func kvLines(m map[string]any) string {
	if len(m) == 0 {
		return "(no data)"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s: %v\n", k, m[k])
	}
	return b.String()
}

// jsonField decodes a form field that carries JSON. A leading '@' reads the
// value from a file instead, so a schema or tool definition can be pasted into
// a file rather than a one-line input.
func jsonField(value string) (any, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return nil, nil
	}
	if strings.HasPrefix(v, "@") {
		data, err := os.ReadFile(strings.TrimPrefix(v, "@"))
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", v, err)
		}
		v = string(data)
	}
	var out any
	if err := json.Unmarshal([]byte(v), &out); err != nil {
		return nil, fmt.Errorf("not valid JSON: %w", err)
	}
	return out, nil
}
