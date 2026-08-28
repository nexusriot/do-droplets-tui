package tui

import (
	"context"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/table"
)

// paneMenu is the index every additional resource hangs off. The original
// tabs keep their number/letter keys; there are more resources than free keys,
// so everything else is reached through here (`g`).
const paneMenu = "menu"

// paneRegistry is populated by the registerPanes calls in the panes_*.go
// files. Keeping it a map means a new resource is one entry, not a new state
// plus update/view functions.
var paneRegistry = map[string]pane{}

func registerPanes(panes ...pane) {
	for _, p := range panes {
		paneRegistry[p.ID] = p
	}
}

// paneByHotkey resolves the single letter shown beside a resource in the
// index. Letters are unique across every group, which TestPaneHotkeysAreUnique
// asserts.
func paneByHotkey(key string) (string, bool) {
	if len(key) != 1 {
		return "", false
	}
	for _, p := range paneRegistry {
		if p.Group != "" && p.Hotkey == key {
			return p.ID, true
		}
	}
	return "", false
}

func paneByID(id string) (pane, bool) {
	if id == paneMenu {
		return menuPane(), true
	}
	p, ok := paneRegistry[id]
	return p, ok
}

// menuGroups orders the sections of the resource menu.
var menuGroups = []string{"Infrastructure", "Account", "Gradient AI", "Inference"}

func menuPane() pane {
	return pane{
		ID:    paneMenu,
		Title: "Resources",
		Columns: []table.Column{
			col("Group", 16),
			col("Resource", 28),
			col("What's there", 46),
		},
		ChildFunc: func(sel paneItem) string { return sel.ID },
		Load: func(ctx context.Context, c paneCtx, parent paneItem) (paneData, error) {
			var data paneData
			for _, p := range sortedPanes() {
				if p.Group == "" {
					continue // child panes are reached by drilling in
				}
				name := p.Title
				if p.Hotkey != "" {
					name = "[" + p.Hotkey + "] " + name
				}
				data.Rows = append(data.Rows, row(p.Group, name, paneSummary(p)))
				data.Items = append(data.Items, paneItem{ID: p.ID, Name: p.Title})
			}
			data.Note = "enter opens a resource"
			return data, nil
		},
	}
}

// sortedPanes orders top-level panes by menu group, then title, so the index
// reads the same on every run (map iteration order does not).
func sortedPanes() []pane {
	out := make([]pane, 0, len(paneRegistry))
	for _, p := range paneRegistry {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		gi, gj := groupIndex(out[i].Group), groupIndex(out[j].Group)
		if gi != gj {
			return gi < gj
		}
		return out[i].Title < out[j].Title
	})
	return out
}

func groupIndex(group string) int {
	for i, g := range menuGroups {
		if g == group {
			return i
		}
	}
	return len(menuGroups)
}

// paneSummary lists a pane's actions, which is what the menu column shows.
func paneSummary(p pane) string {
	if len(p.Actions) == 0 {
		if p.Child != "" {
			return "browse, drill in"
		}
		return "browse"
	}
	names := make([]string, 0, len(p.Actions))
	for _, a := range p.Actions {
		names = append(names, strings.ToLower(a.Name))
	}
	return strings.Join(names, ", ")
}
