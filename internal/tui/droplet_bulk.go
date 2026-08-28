package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nexusriot/do-droplets-tui/internal/do"
)

// Bulk droplet actions. The Electron app has checkboxes; a table-driven
// terminal has a cursor, so the set of droplets is given as a CSV that
// pre-fills with whatever the cursor is on.

// bulkDropletActions are the actions that make sense to apply to many droplets
// at once, in the order the form's help lists them.
var bulkDropletActions = []string{
	"power_on", "power_off", "shutdown", "reboot", "power_cycle",
	"enable_backups", "disable_backups", "enable_ipv6", "snapshot", "tag", "delete",
}

// beginBulkDropletAction opens the bulk form from the droplets list.
func (m Model) beginBulkDropletAction(cmds []tea.Cmd) (Model, []tea.Cmd) {
	selected := ""
	if id, ok := m.currentSelectedDropletID(); ok {
		selected = itoa(id)
	}
	action := actionSpec{
		Name: "Bulk droplet action",
		Form: []fieldSpec{
			{Label: "Droplet IDs", Placeholder: "CSV", Default: func(paneItem) string { return selected }},
			{Label: "Action", Placeholder: strings.Join(bulkDropletActions, " | ")},
			{Label: "Argument", Placeholder: "snapshot: name prefix | tag: tag name"},
		},
		Confirm: func(_ paneItem, in formValues) string {
			return fmt.Sprintf("Run %s on droplets %s?\nThis applies to every id listed.",
				in.get("Action"), in.get("Droplet IDs"))
		},
		Run: runBulkDropletAction,
	}
	return m.beginAction("droplets", action, paneItem{}, stateDroplets, cmds)
}

func runBulkDropletAction(ctx context.Context, c paneCtx, _ paneItem, in formValues) (string, error) {
	ids, err := do.ParseCSVInts(in.get("Droplet IDs"))
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", fmt.Errorf("at least one droplet id is required")
	}
	action := strings.ToLower(in.get("Action"))
	arg := in.get("Argument")

	var failures []string
	for _, id := range ids {
		if err := applyDropletAction(ctx, c.api, action, id, arg); err != nil {
			failures = append(failures, fmt.Sprintf("%d: %v", id, err))
		}
	}
	if len(failures) > 0 {
		// Report the whole outcome rather than aborting on the first failure:
		// with a bulk action the user needs to know which ones did land.
		return "", fmt.Errorf("%d of %d failed — %s", len(failures), len(ids), strings.Join(failures, "; "))
	}
	return fmt.Sprintf("%s applied to %d droplet(s)", action, len(ids)), nil
}

func applyDropletAction(ctx context.Context, api api, action string, id int, arg string) error {
	switch action {
	case "power_on":
		return api.PowerOn(ctx, id)
	case "power_off":
		return api.PowerOff(ctx, id)
	case "shutdown":
		return api.Shutdown(ctx, id)
	case "reboot":
		return api.Reboot(ctx, id)
	case "power_cycle":
		return api.PowerCycle(ctx, id)
	case "enable_backups":
		return api.EnableBackups(ctx, id)
	case "disable_backups":
		return api.DisableBackups(ctx, id)
	case "enable_ipv6":
		return api.EnableIPv6(ctx, id)
	case "snapshot":
		name := arg
		if name == "" {
			name = "bulk"
		}
		return api.SnapshotDroplet(ctx, id, fmt.Sprintf("%s-%d", name, id))
	case "tag":
		if arg == "" {
			return fmt.Errorf("a tag name is required")
		}
		return api.TagDroplets(ctx, arg, []int{id})
	case "delete":
		return api.DeleteDroplet(ctx, id)
	default:
		return fmt.Errorf("unknown bulk action %q", action)
	}
}
