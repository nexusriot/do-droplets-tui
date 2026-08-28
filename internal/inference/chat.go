package inference

import (
	"context"
	"encoding/json"
)

// ChatMessage is one turn of the conversation. Content is a plain string for
// the ordinary case; the field is `any` so a multi-modal content array can go
// through unchanged.
type ChatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
	Name    string `json:"name,omitempty"`
}

// ChatOptions is the full documented /v1/chat/completions body. Everything
// optional is a pointer or an empty-able value, so an untouched form field is
// never sent.
type ChatOptions struct {
	Model    string
	Messages []ChatMessage
	// SystemPrompt is prepended as a system message unless the conversation
	// already opens with one.
	SystemPrompt string

	FrequencyPenalty    *float64
	LogitBias           map[string]any
	Logprobs            *bool
	MaxCompletionTokens *int
	MaxTokens           *int
	Metadata            map[string]any
	N                   *int
	PresencePenalty     *float64
	ReasoningEffort     string
	Seed                *int
	Stop                []string
	Temperature         *float64
	ToolChoice          any
	Tools               []any
	TopLogprobs         *int
	TopP                *float64
	User                string

	// IncludeUsage asks a stream for its token counts in a trailing event.
	// It defaults to on; set it to Bool(false) to opt out.
	IncludeUsage *bool

	// Agent-only retrieval knobs, ignored by the serverless surface.
	AgentURL             string
	AgentKey             string
	K                    *int
	RetrievalMethod      string
	IncludeRetrievalInfo *bool
}

// ChatBody builds the request body shared by the blocking and streaming calls.
func ChatBody(o ChatOptions) body {
	return body{"messages": WithSystem(o.Messages, o.SystemPrompt)}.
		set("model", o.Model).
		set("frequency_penalty", o.FrequencyPenalty).
		set("logit_bias", o.LogitBias).
		set("logprobs", o.Logprobs).
		set("max_completion_tokens", o.MaxCompletionTokens).
		set("max_tokens", o.MaxTokens).
		set("metadata", o.Metadata).
		set("n", o.N).
		set("presence_penalty", o.PresencePenalty).
		set("reasoning_effort", o.ReasoningEffort).
		set("seed", o.Seed).
		set("stop", o.Stop).
		set("temperature", o.Temperature).
		set("tool_choice", o.ToolChoice).
		set("tools", o.Tools).
		set("top_logprobs", o.TopLogprobs).
		set("top_p", o.TopP).
		set("user", o.User)
}

// WithSystem prepends a system prompt unless the conversation already opens
// with one.
func WithSystem(messages []ChatMessage, systemPrompt string) []ChatMessage {
	sp := trimSpace(systemPrompt)
	if sp == "" {
		return messages
	}
	if len(messages) > 0 && messages[0].Role == "system" {
		return messages
	}
	return append([]ChatMessage{{Role: "system", Content: sp}}, messages...)
}

// serverlessChatBody fills in a model when the caller left it blank —
// serverless requires one, a deployed agent picks its own.
func serverlessChatBody(o ChatOptions) body {
	if o.Model == "" {
		o.Model = DefaultChatModel
	}
	return ChatBody(o)
}

func (c *Client) Chat(ctx context.Context, o ChatOptions) (*Result, error) {
	var raw map[string]any
	if err := c.post(ctx, target{}, "/chat/completions", serverlessChatBody(o), &raw); err != nil {
		return nil, err
	}
	return chatResult(raw), nil
}

// ChatStream streams a reply. onDelta is called per token chunk; the returned
// Result carries the assembled text plus whatever else the stream reported.
func (c *Client) ChatStream(ctx context.Context, o ChatOptions, onDelta func(string)) (*Result, error) {
	b := merge(serverlessChatBody(o), streamFlags(o.IncludeUsage))
	resp, err := c.rawPost(ctx, target{}, "/chat/completions", b)
	if err != nil {
		return nil, err
	}
	return consumeSSE(resp, onDelta, pickOpenAIDelta, accumulateOpenAIToolCalls)
}

// streamFlags turns on streaming and, unless opted out, asks for usage in the
// trailing event — `include_usage` only exists as a stream option.
func streamFlags(includeUsage *bool) body {
	b := body{"stream": true}
	if includeUsage == nil || *includeUsage {
		b["stream_options"] = map[string]any{"include_usage": true}
	}
	return b
}

func chatResult(raw map[string]any) *Result {
	res := &Result{Raw: raw}
	choices, _ := raw["choices"].([]any)
	if len(choices) == 0 {
		res.Usage = usageFrom(raw)
		return res
	}
	choice, _ := choices[0].(map[string]any)
	if choice == nil {
		res.Usage = usageFrom(raw)
		return res
	}
	if fr, ok := choice["finish_reason"].(string); ok {
		res.FinishReason = fr
	}
	msg, _ := choice["message"].(map[string]any)
	if msg != nil {
		if text, ok := msg["content"].(string); ok {
			res.Text = text
		}
		res.ToolCalls = openAIToolCalls(msg["tool_calls"])
	}
	res.Usage = usageFrom(raw)
	return res
}

func openAIToolCalls(v any) []ToolCall {
	list, _ := v.([]any)
	out := make([]ToolCall, 0, len(list))
	for _, item := range list {
		m, _ := item.(map[string]any)
		if m == nil {
			continue
		}
		tc := ToolCall{Type: "function"}
		if id, ok := m["id"].(string); ok {
			tc.ID = id
		}
		if t, ok := m["type"].(string); ok && t != "" {
			tc.Type = t
		}
		if fn, ok := m["function"].(map[string]any); ok {
			if name, ok := fn["name"].(string); ok {
				tc.Name = name
			}
			if args, ok := fn["arguments"].(string); ok {
				tc.Arguments = args
			}
		}
		out = append(out, tc)
	}
	return out
}

func usageFrom(raw map[string]any) *Usage {
	u, ok := raw["usage"].(map[string]any)
	if !ok {
		return nil
	}
	data, err := json.Marshal(u)
	if err != nil {
		return nil
	}
	var usage Usage
	if json.Unmarshal(data, &usage) != nil {
		return nil
	}
	return &usage
}

func pickOpenAIDelta(event map[string]json.RawMessage) string {
	delta := openAIDelta(event)
	if delta == nil {
		return ""
	}
	if raw, ok := delta["content"]; ok {
		return unmarshalString(raw)
	}
	return ""
}

func openAIDelta(event map[string]json.RawMessage) map[string]json.RawMessage {
	raw, ok := event["choices"]
	if !ok {
		return nil
	}
	var choices []struct {
		Delta map[string]json.RawMessage `json:"delta"`
	}
	if json.Unmarshal(raw, &choices) != nil || len(choices) == 0 {
		return nil
	}
	return choices[0].Delta
}

// accumulateOpenAIToolCalls reassembles tool calls that arrive as fragments
// keyed by index, with the JSON arguments split across events.
func accumulateOpenAIToolCalls(event map[string]json.RawMessage, acc *streamAcc) {
	delta := openAIDelta(event)
	if delta == nil {
		return
	}
	raw, ok := delta["tool_calls"]
	if !ok {
		return
	}
	var frags []struct {
		Index    *int   `json:"index"`
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	}
	if json.Unmarshal(raw, &frags) != nil {
		return
	}
	for i, frag := range frags {
		index := i
		if frag.Index != nil {
			index = *frag.Index
		}
		tc := acc.toolCall(index)
		if frag.ID != "" {
			tc.ID = frag.ID
		}
		if frag.Type != "" {
			tc.Type = frag.Type
		}
		if frag.Function.Name != "" {
			tc.Name = frag.Function.Name
		}
		tc.Arguments += frag.Function.Arguments
	}
}
