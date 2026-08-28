package tui

import (
	"context"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/table"
	"github.com/digitalocean/godo"

	"github.com/nexusriot/do-droplets-tui/internal/do"
)

func TestPaneRegistryIsWellFormed(t *testing.T) {
	if len(paneRegistry) == 0 {
		t.Fatal("no panes registered — the init() functions in panes_*.go did not run")
	}
	for id, p := range paneRegistry {
		if p.ID != id {
			t.Errorf("pane %q is registered under key %q", p.ID, id)
		}
		if p.Title == "" {
			t.Errorf("pane %q has no title", id)
		}
		if p.Load == nil {
			t.Errorf("pane %q has no loader", id)
		}
		if len(p.Columns) == 0 {
			t.Errorf("pane %q has no columns", id)
		}
		if p.Child != "" {
			if _, ok := paneByID(p.Child); !ok {
				t.Errorf("pane %q drills into unknown pane %q", id, p.Child)
			}
		}
	}
}

// Every letter shown in the resource index has to open exactly one thing —
// otherwise pressing it silently opens whichever pane the map iterated to
// first.
func TestPaneHotkeysAreUnique(t *testing.T) {
	byKey := map[string][]string{}
	for _, p := range paneRegistry {
		if p.Group == "" || p.Hotkey == "" {
			continue
		}
		byKey[p.Hotkey] = append(byKey[p.Hotkey], p.ID)
	}
	for key, ids := range byKey {
		if len(ids) > 1 {
			sort.Strings(ids)
			t.Errorf("menu hotkey %q is bound to %v", key, ids)
		}
	}
}

// A pane's action keys must not shadow each other or the browser's own keys.
func TestPaneActionKeysDoNotCollide(t *testing.T) {
	// updateBrowse handles these before it reaches a pane's own actions, so a
	// pane binding one of them would silently never fire.
	reserved := map[string]string{
		"esc": "back", "r": "refresh", "f": "filter", "s": "sort",
		"enter": "open", "X": "export",
	}
	for id, p := range paneRegistry {
		seen := map[string]bool{}
		for _, a := range p.Actions {
			if a.Key == "" {
				t.Errorf("pane %q has an action with no key: %s", id, a.Name)
				continue
			}
			if what, ok := reserved[a.Key]; ok {
				t.Errorf("pane %q binds %q for %q, which the browser reserves for %s",
					id, a.Key, a.Name, what)
			}
			if seen[a.Key] {
				t.Errorf("pane %q binds %q twice", id, a.Key)
			}
			seen[a.Key] = true
			if a.Name == "" {
				t.Errorf("pane %q has an unnamed action on %q", id, a.Key)
			}
			if a.Run == nil {
				t.Errorf("pane %q action %q has no Run", id, a.Name)
			}
		}
	}
}

// Anything that mutates the account must route through a confirm dialog first
// — that invariant is the whole reason a destructive key press is safe here.
func TestPaneActionsConfirmBeforeMutating(t *testing.T) {
	for id, p := range paneRegistry {
		for _, a := range p.Actions {
			if a.ReadOnly || a.Confirm != nil {
				continue
			}
			t.Errorf("pane %q action %q mutates without confirming (mark it ReadOnly if it only fetches)", id, a.Name)
		}
	}
}

// The read-only marker is an assertion about the action, so spot-check that it
// is not being used to wave a destructive verb through.
func TestReadOnlyActionsAreNamedLikeReads(t *testing.T) {
	mutating := []string{"delete", "create", "add ", "remove", "revoke", "detach", "attach", "untag", "rollback", "resize"}
	for id, p := range paneRegistry {
		for _, a := range p.Actions {
			if !a.ReadOnly {
				continue
			}
			name := strings.ToLower(a.Name)
			for _, word := range mutating {
				if strings.Contains(name, word) {
					t.Errorf("pane %q action %q is marked ReadOnly but reads as a mutation", id, a.Name)
				}
			}
		}
	}
}

func TestMenuListsEveryTopLevelPane(t *testing.T) {
	menu := menuPane()
	data, err := menu.Load(nil, paneCtx{}, paneItem{})
	if err != nil {
		t.Fatalf("loading the menu: %v", err)
	}
	listed := map[string]bool{}
	for _, item := range data.Items {
		listed[item.ID] = true
	}
	for id, p := range paneRegistry {
		if p.Group == "" {
			continue // child panes are reached by drilling in
		}
		if !listed[id] {
			t.Errorf("top-level pane %q is missing from the index", id)
		}
	}
	// Child panes must NOT clutter the index.
	for _, item := range data.Items {
		if p, ok := paneByID(item.ID); ok && p.Group == "" {
			t.Errorf("child pane %q should not appear in the index", item.ID)
		}
	}
}

func TestMenuHotkeyResolves(t *testing.T) {
	for id, p := range paneRegistry {
		if p.Group == "" || p.Hotkey == "" {
			continue
		}
		got, ok := paneByHotkey(p.Hotkey)
		if !ok || got != id {
			t.Errorf("hotkey %q resolved to %q, want %q", p.Hotkey, got, id)
		}
	}
	if _, ok := paneByHotkey("enter"); ok {
		t.Error("a multi-character key must never match a hotkey")
	}
}

func testFrame(rows []table.Row, items []paneItem) paneFrame {
	return paneFrame{
		table:   table.New(table.WithColumns([]table.Column{col("A", 10), col("B", 10)})),
		rows:    rows,
		items:   items,
		sortBy:  -1,
		sortAsc: true,
	}
}

func TestFilterRowsANDsTermsAndExcludes(t *testing.T) {
	rows := []table.Row{
		{"web-1", "running"},
		{"web-2", "off"},
		{"db-1", "running"},
	}
	items := []paneItem{{ID: "1"}, {ID: "2"}, {ID: "3"}}

	got, gotItems := filterRows(rows, items, "web running")
	if len(got) != 1 || got[0][0] != "web-1" {
		t.Errorf("AND of two terms = %v", got)
	}
	if len(gotItems) != 1 || gotItems[0].ID != "1" {
		t.Errorf("items must stay aligned with rows, got %+v", gotItems)
	}

	got, _ = filterRows(rows, items, "running -db")
	if len(got) != 1 || got[0][0] != "web-1" {
		t.Errorf("a -term should exclude, got %v", got)
	}

	got, _ = filterRows(rows, items, "WEB")
	if len(got) != 2 {
		t.Errorf("matching should be case-insensitive, got %v", got)
	}
}

func TestSortRowsNumericAndEmptyLast(t *testing.T) {
	rows := []table.Row{{"a", "10"}, {"b", "9"}, {"c", ""}, {"d", "100"}}
	items := []paneItem{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}

	got, gotItems := sortRows(rows, items, 1, true)
	// Numeric ordering, not lexical: 9 < 10 < 100.
	want := []string{"b", "a", "d", "c"}
	for i, w := range want {
		if got[i][0] != w {
			t.Fatalf("ascending order = %v, want %v", got, want)
		}
		if gotItems[i].ID != w {
			t.Fatalf("items lost alignment: %+v", gotItems)
		}
	}
	// The empty cell stays last in both directions.
	got, _ = sortRows(rows, items, 1, false)
	if got[len(got)-1][1] != "" {
		t.Errorf("descending order = %v, want the empty cell last", got)
	}
}

func TestSortRowsLexicalWhenNotNumeric(t *testing.T) {
	rows := []table.Row{{"b", "x"}, {"a", "y"}}
	got, _ := sortRows(rows, nil, 0, true)
	if got[0][0] != "a" {
		t.Errorf("got %v", got)
	}
}

func TestApplyViewKeepsCursorInRange(t *testing.T) {
	f := testFrame([]table.Row{{"a", "1"}, {"b", "2"}, {"c", "3"}}, []paneItem{{ID: "a"}, {ID: "b"}, {ID: "c"}})
	f = applyView(f)
	f.table.SetCursor(2)

	// A filter that leaves one row must not strand the cursor past the end.
	f.filter = "a"
	f = applyView(f)
	if f.table.Cursor() != 0 {
		t.Errorf("cursor = %d, want 0", f.table.Cursor())
	}
	if len(f.items) != 1 || f.items[0].ID != "a" {
		t.Errorf("items = %+v", f.items)
	}
}

func TestFormValues(t *testing.T) {
	in := formValues{"Name": "  web  ", "Tags": "a, b ,", "On": "YES", "Off": "n"}
	if in.get("Name") != "web" {
		t.Errorf("get = %q", in.get("Name"))
	}
	if in.raw("Name") != "  web  " {
		t.Errorf("raw should preserve whitespace, got %q", in.raw("Name"))
	}
	if !reflect.DeepEqual(in.list("Tags"), []string{"a", "b"}) {
		t.Errorf("list = %#v", in.list("Tags"))
	}
	if !in.yes("On") || in.yes("Off") || in.yes("Missing") {
		t.Error("yes/no parsing is wrong")
	}
}

func TestJSONField(t *testing.T) {
	v, err := jsonField(` {"a":1} `)
	if err != nil {
		t.Fatalf("jsonField: %v", err)
	}
	obj, ok := v.(map[string]any)
	if !ok || obj["a"] != float64(1) {
		t.Errorf("v = %#v", v)
	}
	if v, err := jsonField("   "); v != nil || err != nil {
		t.Errorf("an empty field means \"not set\": %v, %v", v, err)
	}
	if _, err := jsonField("not json"); err == nil {
		t.Error("malformed JSON must be reported before the request goes out")
	}
	if _, err := jsonField("@/nonexistent/file.json"); err == nil {
		t.Error("an unreadable @file must be reported")
	}
}

func TestShortenAndHelpers(t *testing.T) {
	if got := shorten("abcdef", 4); got != "abc…" {
		t.Errorf("shorten = %q", got)
	}
	if got := shorten("ab", 10); got != "ab" {
		t.Errorf("shorten should leave short strings alone, got %q", got)
	}
	if yesNo(true) != "yes" || yesNo(false) != "no" {
		t.Error("yesNo is wrong")
	}
	if orDash("  ") != "-" || orDash("x") != "x" {
		t.Error("orDash is wrong")
	}
}

func TestKVLines(t *testing.T) {
	got := kvLines(map[string]any{"b": 2, "a": 1})
	// Sorted so a detail view does not reshuffle between refreshes.
	if got != "a: 1\nb: 2\n" {
		t.Errorf("got %q", got)
	}
	if kvLines(nil) != "(no data)" {
		t.Errorf("nil map = %q", kvLines(nil))
	}
}

func TestListingPrefix(t *testing.T) {
	// A file row reports the level it is displayed in.
	file := paneItem{Fields: map[string]string{"kind": "object", "prefix": "logs/"}}
	if got := listingPrefix(file); got != "logs/" {
		t.Errorf("got %q", got)
	}
	// A folder row's own prefix is one level deeper, so uploads must land in
	// its parent, which is the level actually on screen.
	folder := paneItem{Fields: map[string]string{"kind": "folder", "prefix": "logs/2026/"}}
	if got := listingPrefix(folder); got != "logs/" {
		t.Errorf("got %q, want the parent level", got)
	}
	root := paneItem{Fields: map[string]string{"kind": "folder", "prefix": "logs/"}}
	if got := listingPrefix(root); got != "" {
		t.Errorf("got %q, want the bucket root", got)
	}
}

func TestHumanBytes(t *testing.T) {
	cases := map[int64]string{
		0:       "0 B",
		512:     "512 B",
		2048:    "2.0 KB",
		5 << 20: "5.0 MB",
		3 << 30: "3.0 GB",
	}
	for in, want := range cases {
		if got := humanBytes(in); got != want {
			t.Errorf("humanBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestRemoveFirewallRuleResolvesTheNumberedRule(t *testing.T) {
	m := newTestModel(t)
	m.firewallDetails = &do.FirewallDetails{
		Row: do.FirewallRow{ID: "fw1", Name: "web"},
		InboundRaw: []godo.InboundRule{
			{Protocol: "tcp", PortRange: "22"},
			{Protocol: "tcp", PortRange: "80"},
		},
		OutboundRaw: []godo.OutboundRule{{Protocol: "udp", PortRange: "53"}},
	}
	f := &fakeAPI{}
	ctx := context.Background()
	sel := m.firewallItem()

	if _, err := m.removeFirewallRule(ctx, paneCtx{api: f}, sel,
		formValues{"Direction": "in", "Rule number": "2"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !f.called("RemoveFirewallRulesRaw") {
		t.Error("removal must go through the exact-match endpoint")
	}

	// Out-of-range and non-numeric input are caught before any request.
	for _, in := range []formValues{
		{"Direction": "in", "Rule number": "3"},
		{"Direction": "out", "Rule number": "2"},
		{"Direction": "in", "Rule number": "0"},
		{"Direction": "in", "Rule number": "x"},
	} {
		if _, err := m.removeFirewallRule(ctx, paneCtx{api: f}, sel, in); err == nil {
			t.Errorf("%v should have been rejected", in)
		}
	}

	// With nothing loaded there is no rule to name.
	empty := newTestModel(t)
	if _, err := empty.removeFirewallRule(ctx, paneCtx{api: f}, sel,
		formValues{"Direction": "in", "Rule number": "1"}); err == nil {
		t.Error("removing a rule with no firewall loaded should fail")
	}
}

func TestFirewallItemFallsBackWhenNothingIsLoaded(t *testing.T) {
	m := newTestModel(t)
	item := m.firewallItem()
	if item.ID != "" || item.Name != "(none loaded)" {
		t.Errorf("item = %+v", item)
	}
}

// Two spellings of the same number must not each claim to sort before the
// other; an inconsistent comparator gives sort.SliceStable licence to produce
// any order at all.
func TestSortRowsConsistentOnEqualNumbers(t *testing.T) {
	rows := []table.Row{{"a", "1"}, {"b", "1.0"}, {"c", "1.00"}, {"d", "2"}}
	for _, asc := range []bool{true, false} {
		got, _ := sortRows(rows, nil, 1, asc)
		// The three equal values stay in input order (stable), and 2 is at the
		// far end whichever way we sorted.
		var equalOrder []string
		for _, r := range got {
			if r[0] != "d" {
				equalOrder = append(equalOrder, r[0])
			}
		}
		if !reflect.DeepEqual(equalOrder, []string{"a", "b", "c"}) {
			t.Errorf("asc=%v: equal values reordered: %v", asc, got)
		}
		if asc && got[3][0] != "d" {
			t.Errorf("asc: largest should be last, got %v", got)
		}
		if !asc && got[0][0] != "d" {
			t.Errorf("desc: largest should be first, got %v", got)
		}
	}
}
