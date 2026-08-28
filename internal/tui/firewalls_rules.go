package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/digitalocean/godo"
)

// Removing a firewall rule and editing a firewall's tag membership. Both use
// the declarative form machinery rather than states of their own — see
// beginAction in browse.go.

// beginRemoveFirewallRule asks which of the numbered rules to drop. The API
// matches a rule field for field, so the removal echoes back the exact object
// the detail view listed.
func (m Model) beginRemoveFirewallRule(cmds []tea.Cmd) (Model, []tea.Cmd) {
	action := actionSpec{
		Name: "Remove firewall rule",
		Form: []fieldSpec{
			{Label: "Direction", Placeholder: "in | out"},
			{Label: "Rule number", Placeholder: "as numbered on the details screen"},
		},
		Confirm: func(sel paneItem, in formValues) string {
			return fmt.Sprintf("Remove %sbound rule #%s from firewall %q?",
				strings.ToLower(in.get("Direction")), in.get("Rule number"), sel.Name)
		},
		Run: m.removeFirewallRule,
	}
	return m.beginAction("firewall", action, m.firewallItem(), stateFirewallDetails, cmds)
}

// removeFirewallRule resolves the numbered rule against the details currently
// on screen; the raw rules travel in the item so the Run closure needs no
// Model.
func (m Model) removeFirewallRule(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
	details := m.firewallDetails
	if details == nil {
		return "", fmt.Errorf("no firewall loaded")
	}
	n, err := strconv.Atoi(in.get("Rule number"))
	if err != nil {
		return "", fmt.Errorf("rule number must be a number")
	}
	outbound := strings.HasPrefix(strings.ToLower(in.get("Direction")), "out")

	if outbound {
		if n < 1 || n > len(details.OutboundRaw) {
			return "", fmt.Errorf("outbound rule %d does not exist (there are %d)", n, len(details.OutboundRaw))
		}
		rule := details.OutboundRaw[n-1]
		return "Outbound rule removed", c.api.RemoveFirewallRulesRaw(ctx, sel.ID, nil, rule2slice(rule))
	}
	if n < 1 || n > len(details.InboundRaw) {
		return "", fmt.Errorf("inbound rule %d does not exist (there are %d)", n, len(details.InboundRaw))
	}
	rule := details.InboundRaw[n-1]
	return "Inbound rule removed", c.api.RemoveFirewallRulesRaw(ctx, sel.ID, rule1slice(rule), nil)
}

func (m Model) beginFirewallTags(add bool, cmds []tea.Cmd) (Model, []tea.Cmd) {
	verb := "Add"
	if !add {
		verb = "Remove"
	}
	action := actionSpec{
		Name: verb + " firewall tags",
		Form: []fieldSpec{{Label: "Tags", Placeholder: "CSV of tag names"}},
		Confirm: func(sel paneItem, in formValues) string {
			return fmt.Sprintf("%s tags %s %s firewall %q?\nA tagged droplet is covered by the firewall automatically.",
				verb, in.get("Tags"), prepositionFor(add), sel.Name)
		},
		Run: func(ctx context.Context, c paneCtx, sel paneItem, in formValues) (string, error) {
			tags := in.list("Tags")
			if len(tags) == 0 {
				return "", fmt.Errorf("at least one tag is required")
			}
			if add {
				return "Tags added", c.api.AddFirewallTags(ctx, sel.ID, tags...)
			}
			return "Tags removed", c.api.RemoveFirewallTags(ctx, sel.ID, tags...)
		},
	}
	return m.beginAction("firewall", action, m.firewallItem(), stateFirewallDetails, cmds)
}

func rule1slice(r godo.InboundRule) []godo.InboundRule   { return []godo.InboundRule{r} }
func rule2slice(r godo.OutboundRule) []godo.OutboundRule { return []godo.OutboundRule{r} }

func prepositionFor(add bool) string {
	if add {
		return "to"
	}
	return "from"
}

// firewallItem packages the loaded firewall as the selection an action acts on.
func (m Model) firewallItem() paneItem {
	return paneItem{ID: m.firewallID(), Name: m.firewallName()}
}
