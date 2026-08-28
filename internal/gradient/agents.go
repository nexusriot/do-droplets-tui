package gradient

import (
	"context"
	"encoding/json"
)

// ---- regions -------------------------------------------------------------

func (c *Client) ListRegions(ctx context.Context) ([]RegionRow, error) {
	return listRows(ctx, c, genAI+"/regions", "regions", mapRegion)
}

// ---- agents --------------------------------------------------------------

type CreateAgentReq struct {
	Name                 string
	Instruction          string
	Description          string
	ModelUUID            string
	ModelRouterUUID      string
	RouterPresetSlug     string
	ProjectID            string
	Region               string
	AnthropicKeyUUID     string
	OpenAIKeyUUID        string
	ModelProviderKeyUUID string
	ReasoningEffort      string
	KnowledgeBaseUUIDs   []string
	WorkspaceUUID        string
	Tags                 []string
	MCPServers           []any
	ThinkingTokenBudget  int
	WebFetchEnabled      *bool
	WebSearchEnabled     *bool
}

func (c *Client) ListAgents(ctx context.Context, onlyDeployed bool) ([]AgentRow, error) {
	q := ""
	if onlyDeployed {
		q = "?only_deployed=true"
	}
	return listRows(ctx, c, genAI+"/agents"+q, "agents", mapAgent)
}

func (c *Client) GetAgent(ctx context.Context, uuid string) (*AgentRow, error) {
	var out struct {
		Agent agentWire `json:"agent"`
	}
	if err := c.get(ctx, genAI+"/agents/"+enc(uuid), &out); err != nil {
		return nil, err
	}
	row := out.Agent.row()
	return &row, nil
}

func (c *Client) CreateAgent(ctx context.Context, r CreateAgentReq) (*AgentRow, error) {
	b := body{}.
		setStr("name", r.Name).
		setStr("instruction", r.Instruction).
		setStr("description", r.Description).
		setStr("model_uuid", r.ModelUUID).
		setStr("model_router_uuid", r.ModelRouterUUID).
		setStr("router_preset_slug", r.RouterPresetSlug).
		setStr("project_id", r.ProjectID).
		setStr("region", r.Region).
		setStr("anthropic_key_uuid", r.AnthropicKeyUUID).
		setStr("open_ai_key_uuid", r.OpenAIKeyUUID).
		setStr("model_provider_key_uuid", r.ModelProviderKeyUUID).
		setStr("reasoning_effort", r.ReasoningEffort).
		setStrs("knowledge_base_uuid", r.KnowledgeBaseUUIDs).
		setStr("workspace_uuid", r.WorkspaceUUID).
		setStrs("tags", r.Tags).
		setInt("thinking_token_budget", r.ThinkingTokenBudget).
		setBool("web_fetch_enabled", r.WebFetchEnabled).
		setBool("web_search_enabled", r.WebSearchEnabled)
	if len(r.MCPServers) > 0 {
		b["mcp_servers"] = r.MCPServers
	}
	if _, ok := b["name"]; !ok {
		return nil, errRequired("agent name")
	}
	var out struct {
		Agent agentWire `json:"agent"`
	}
	if err := c.post(ctx, genAI+"/agents", b, &out); err != nil {
		return nil, err
	}
	row := out.Agent.row()
	return &row, nil
}

// UpdateAgent sends a partial representation; only the fields present in
// `fields` are touched.
func (c *Client) UpdateAgent(ctx context.Context, uuid string, fields map[string]any) (*AgentRow, error) {
	var out struct {
		Agent agentWire `json:"agent"`
	}
	if err := c.put(ctx, genAI+"/agents/"+enc(uuid), fields, &out); err != nil {
		return nil, err
	}
	row := out.Agent.row()
	return &row, nil
}

func (c *Client) DeleteAgent(ctx context.Context, uuid string) error {
	return c.del(ctx, genAI+"/agents/"+enc(uuid))
}

// SetAgentVisibility flips a deployed agent between "public" (reachable
// without a key) and "private", the safe default the create flow leaves alone.
func (c *Client) SetAgentVisibility(ctx context.Context, uuid, visibility string) error {
	return c.put(ctx, genAI+"/agents/"+enc(uuid)+"/deployment_visibility",
		map[string]any{"visibility": trim(visibility)}, nil)
}

func (c *Client) GetAgentUsage(ctx context.Context, uuid, start, end string) (map[string]any, error) {
	q := queryString([2]string{"start", trim(start)}, [2]string{"stop", trim(end)})
	var out struct {
		Usage map[string]any `json:"usage"`
	}
	if err := c.get(ctx, genAI+"/agents/"+enc(uuid)+"/usage"+q, &out); err != nil {
		return nil, err
	}
	return out.Usage, nil
}

func (c *Client) ListAgentVersions(ctx context.Context, uuid string) ([]AgentVersionRow, error) {
	return listRows(ctx, c, genAI+"/agents/"+enc(uuid)+"/versions", "agent_versions", mapAgentVersion)
}

func (c *Client) RollbackAgentVersion(ctx context.Context, uuid, versionHash string) error {
	return c.put(ctx, genAI+"/agents/"+enc(uuid)+"/versions",
		map[string]any{"version_hash": trim(versionHash)}, nil)
}

func (c *Client) ListChildAgents(ctx context.Context, uuid string) ([]AgentRow, error) {
	var out struct {
		Children []json.RawMessage `json:"children"`
	}
	if err := c.get(ctx, genAI+"/agents/"+enc(uuid)+"/child_agents", &out); err != nil {
		return nil, err
	}
	rows := make([]AgentRow, 0, len(out.Children))
	for _, raw := range out.Children {
		row, err := mapAgent(raw)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type ChildAgentRoute struct {
	RouteName string
	IfCase    string
	UUID      string
}

// AttachChildAgent hands the parent a route it can call to delegate work.
func (c *Client) AttachChildAgent(ctx context.Context, parentUUID, childUUID string, r ChildAgentRoute) error {
	b := body{
		"parent_agent_uuid": trim(parentUUID),
		"child_agent_uuid":  trim(childUUID),
	}.setStr("route_name", r.RouteName).setStr("if_case", r.IfCase)
	return c.post(ctx, genAI+"/agents/"+enc(parentUUID)+"/child_agents/"+enc(childUUID), b, nil)
}

func (c *Client) UpdateChildAgent(ctx context.Context, parentUUID, childUUID string, r ChildAgentRoute) error {
	b := body{
		"parent_agent_uuid": trim(parentUUID),
		"child_agent_uuid":  trim(childUUID),
	}.setStr("route_name", r.RouteName).setStr("if_case", r.IfCase).setStr("uuid", r.UUID)
	return c.put(ctx, genAI+"/agents/"+enc(parentUUID)+"/child_agents/"+enc(childUUID), b, nil)
}

func (c *Client) DetachChildAgent(ctx context.Context, parentUUID, childUUID string) error {
	return c.del(ctx, genAI+"/agents/"+enc(parentUUID)+"/child_agents/"+enc(childUUID))
}

// ---- agent API keys ------------------------------------------------------

func (c *Client) ListAgentAPIKeys(ctx context.Context, agentUUID string) ([]APIKeyRow, error) {
	return listRows(ctx, c, genAI+"/agents/"+enc(agentUUID)+"/api_keys", "api_key_infos", mapAPIKey)
}

func (c *Client) CreateAgentAPIKey(ctx context.Context, agentUUID, name string) (*APIKeyRow, error) {
	return c.agentKeyCall(ctx, "POST", genAI+"/agents/"+enc(agentUUID)+"/api_keys",
		map[string]any{"agent_uuid": trim(agentUUID), "name": trim(name)})
}

func (c *Client) UpdateAgentAPIKey(ctx context.Context, agentUUID, keyUUID, name string) (*APIKeyRow, error) {
	return c.agentKeyCall(ctx, "PUT", genAI+"/agents/"+enc(agentUUID)+"/api_keys/"+enc(keyUUID),
		map[string]any{"agent_uuid": trim(agentUUID), "api_key_uuid": trim(keyUUID), "name": trim(name)})
}

func (c *Client) DeleteAgentAPIKey(ctx context.Context, agentUUID, keyUUID string) error {
	return c.del(ctx, genAI+"/agents/"+enc(agentUUID)+"/api_keys/"+enc(keyUUID))
}

// RegenerateAgentAPIKey returns a fresh secret; the old one stops working
// immediately.
func (c *Client) RegenerateAgentAPIKey(ctx context.Context, agentUUID, keyUUID string) (*APIKeyRow, error) {
	return c.agentKeyCall(ctx, "PUT", genAI+"/agents/"+enc(agentUUID)+"/api_keys/"+enc(keyUUID)+"/regenerate", nil)
}

func (c *Client) agentKeyCall(ctx context.Context, method, path string, b any) (*APIKeyRow, error) {
	var out struct {
		Info apiKeyWire `json:"api_key_info"`
	}
	if err := c.t.Request(ctx, method, path, b, &out); err != nil {
		return nil, err
	}
	row := out.Info.row()
	return &row, nil
}

// ---- agent functions -----------------------------------------------------

type AgentFunctionReq struct {
	FunctionName  string
	Description   string
	FaasName      string
	FaasNamespace string
	InputSchema   any
	OutputSchema  any
}

func (c *Client) AddAgentFunction(ctx context.Context, agentUUID string, r AgentFunctionReq) error {
	b := body{"agent_uuid": trim(agentUUID)}.
		setStr("function_name", r.FunctionName).
		setStr("description", r.Description).
		setStr("faas_name", r.FaasName).
		setStr("faas_namespace", r.FaasNamespace).
		setAny("input_schema", r.InputSchema).
		setAny("output_schema", r.OutputSchema)
	return c.post(ctx, genAI+"/agents/"+enc(agentUUID)+"/functions", b, nil)
}

func (c *Client) UpdateAgentFunction(ctx context.Context, agentUUID, functionUUID string, r AgentFunctionReq) error {
	b := body{"agent_uuid": trim(agentUUID), "function_uuid": trim(functionUUID)}.
		setStr("function_name", r.FunctionName).
		setStr("description", r.Description).
		setStr("faas_name", r.FaasName).
		setStr("faas_namespace", r.FaasNamespace).
		setAny("input_schema", r.InputSchema).
		setAny("output_schema", r.OutputSchema)
	return c.put(ctx, genAI+"/agents/"+enc(agentUUID)+"/functions/"+enc(functionUUID), b, nil)
}

func (c *Client) DeleteAgentFunction(ctx context.Context, agentUUID, functionUUID string) error {
	return c.del(ctx, genAI+"/agents/"+enc(agentUUID)+"/functions/"+enc(functionUUID))
}

// ---- guardrails & knowledge bases ---------------------------------------

func (c *Client) AttachGuardrail(ctx context.Context, agentUUID, guardrailUUID string) error {
	return c.post(ctx, genAI+"/agents/"+enc(agentUUID)+"/guardrails", map[string]any{
		"agent_uuid":     trim(agentUUID),
		"guardrail_uuid": trim(guardrailUUID),
	}, nil)
}

func (c *Client) DetachGuardrail(ctx context.Context, agentUUID, guardrailUUID string) error {
	return c.del(ctx, genAI+"/agents/"+enc(agentUUID)+"/guardrails/"+enc(guardrailUUID))
}

func (c *Client) AttachKnowledgeBases(ctx context.Context, agentUUID string, kbUUIDs []string) error {
	return c.post(ctx, genAI+"/agents/"+enc(agentUUID)+"/knowledge_bases",
		map[string]any{"knowledge_base_uuids": kbUUIDs}, nil)
}

func (c *Client) AttachKnowledgeBase(ctx context.Context, agentUUID, kbUUID string) error {
	return c.post(ctx, genAI+"/agents/"+enc(agentUUID)+"/knowledge_bases/"+enc(kbUUID), nil, nil)
}

func (c *Client) DetachKnowledgeBase(ctx context.Context, agentUUID, kbUUID string) error {
	return c.del(ctx, genAI+"/agents/"+enc(agentUUID)+"/knowledge_bases/"+enc(kbUUID))
}
