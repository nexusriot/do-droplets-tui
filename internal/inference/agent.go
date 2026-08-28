package inference

import (
	"context"
	"fmt"
	"strings"
)

// A deployed agent answers on its own host with its own key. AgentURL is the
// deployment URL from the agent's detail view.

// `agent=true` is required for agent-based completion behaviour.
const agentChatPath = "/chat/completions?agent=true"

// AgentBase turns a deployment URL into the API root to post at.
func AgentBase(agentURL string) (string, error) {
	u := strings.TrimSpace(agentURL)
	if u == "" {
		return "", fmt.Errorf("agent endpoint URL is not configured")
	}
	lower := strings.ToLower(u)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return "", fmt.Errorf("agent endpoint must be an http(s) URL")
	}
	return strings.TrimRight(u, "/") + "/api/v1", nil
}

// AgentChatBody is /chat/completions plus the retrieval knobs a knowledge base
// adds.
func AgentChatBody(o ChatOptions) body {
	return ChatBody(o).
		set("k", o.K).
		set("retrieval_method", o.RetrievalMethod).
		set("include_retrieval_info", o.IncludeRetrievalInfo)
}

func (c *Client) agentTarget(o ChatOptions) (target, error) {
	base, err := AgentBase(o.AgentURL)
	if err != nil {
		return target{}, err
	}
	key := strings.TrimSpace(o.AgentKey)
	if key == "" {
		return target{}, fmt.Errorf("agent access key not configured")
	}
	return target{baseURL: base, apiKey: key, keyLabel: "agent access key"}, nil
}

func (c *Client) AgentChat(ctx context.Context, o ChatOptions) (*Result, error) {
	t, err := c.agentTarget(o)
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	if err := c.post(ctx, t, agentChatPath, AgentChatBody(o), &raw); err != nil {
		return nil, err
	}
	res := chatResult(raw)
	if retrieval, ok := raw["retrieval"].(map[string]any); ok {
		res.Retrieval = retrieval
	}
	return res, nil
}

func (c *Client) AgentChatStream(ctx context.Context, o ChatOptions, onDelta func(string)) (*Result, error) {
	t, err := c.agentTarget(o)
	if err != nil {
		return nil, err
	}
	b := merge(AgentChatBody(o), streamFlags(o.IncludeUsage))
	resp, err := c.rawPost(ctx, t, agentChatPath, b)
	if err != nil {
		return nil, err
	}
	return consumeSSE(resp, onDelta, pickOpenAIDelta, accumulateOpenAIToolCalls)
}
