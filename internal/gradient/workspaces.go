package gradient

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type CreateWorkspaceReq struct {
	Name        string
	Description string
	AgentUUIDs  []string
}

func (c *Client) ListWorkspaces(ctx context.Context) ([]WorkspaceRow, error) {
	return listRows(ctx, c, genAI+"/workspaces", "workspaces", mapWorkspace)
}

func (c *Client) GetWorkspace(ctx context.Context, uuid string) (*WorkspaceRow, error) {
	var out struct {
		Workspace json.RawMessage `json:"workspace"`
	}
	if err := c.get(ctx, genAI+"/workspaces/"+enc(uuid), &out); err != nil {
		return nil, err
	}
	row, err := mapWorkspace(out.Workspace)
	return &row, err
}

func (c *Client) CreateWorkspace(ctx context.Context, r CreateWorkspaceReq) (*WorkspaceRow, error) {
	b := body{}.
		setStr("name", r.Name).
		setStr("description", r.Description).
		setStrs("agent_uuids", r.AgentUUIDs)
	if _, ok := b["name"]; !ok {
		return nil, errRequired("workspace name")
	}
	var out struct {
		Workspace json.RawMessage `json:"workspace"`
	}
	if err := c.post(ctx, genAI+"/workspaces", b, &out); err != nil {
		return nil, err
	}
	row, err := mapWorkspace(out.Workspace)
	return &row, err
}

func (c *Client) UpdateWorkspace(ctx context.Context, uuid string, fields map[string]any) error {
	b := map[string]any{"workspace_uuid": trim(uuid)}
	for k, v := range fields {
		b[k] = v
	}
	return c.put(ctx, genAI+"/workspaces/"+enc(uuid), b, nil)
}

func (c *Client) DeleteWorkspace(ctx context.Context, uuid string) error {
	return c.del(ctx, genAI+"/workspaces/"+enc(uuid))
}

func (c *Client) ListWorkspaceAgents(ctx context.Context, uuid string) ([]AgentRow, error) {
	return listRows(ctx, c, genAI+"/workspaces/"+enc(uuid)+"/agents", "agents", mapAgent)
}

// MoveAgentsToWorkspace moves agents into this workspace; an agent belongs to
// exactly one. The list is the whole point of the call, so an empty one is
// sent verbatim rather than dropped.
func (c *Client) MoveAgentsToWorkspace(ctx context.Context, uuid string, agentUUIDs []string) error {
	if agentUUIDs == nil {
		agentUUIDs = []string{}
	}
	return c.put(ctx, genAI+"/workspaces/"+enc(uuid)+"/agents", map[string]any{
		"workspace_uuid": trim(uuid),
		"agent_uuids":    agentUUIDs,
	}, nil)
}

func (c *Client) ListWorkspaceTestCases(ctx context.Context, uuid string) ([]TestCaseRow, error) {
	return c.testCasesAt(ctx, genAI+"/workspaces/"+enc(uuid)+"/evaluation_test_cases")
}

func formatFloat(f float64) string { return fmt.Sprintf("%g", f) }

func joinComma(parts []string) string { return strings.Join(parts, ", ") }
