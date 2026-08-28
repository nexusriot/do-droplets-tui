package inference

import (
	"context"
	"encoding/json"
)

// The Anthropic-compatible surface. Unlike /chat/completions this takes
// max_tokens as a required field and keeps the system prompt out of the
// message list.

type MessagesOptions struct {
	Model    string
	Messages []ChatMessage
	System   string
	// MaxTokens is required by this API; it defaults to 1024.
	MaxTokens       *int
	UserID          string
	Metadata        map[string]any
	ReasoningEffort string
	Speed           string
	StopSequences   []string
	Temperature     *float64
	Thinking        map[string]any
	ToolChoice      any
	Tools           []any
	TopK            *int
	TopP            *float64
}

func MessagesBody(o MessagesOptions) body {
	model := o.Model
	if model == "" {
		model = DefaultMessagesModel
	}
	maxTokens := 1024
	if o.MaxTokens != nil && *o.MaxTokens > 0 {
		maxTokens = *o.MaxTokens
	}
	b := body{
		"model":      model,
		"messages":   o.Messages,
		"max_tokens": maxTokens,
	}.
		set("system", o.System).
		set("reasoning_effort", o.ReasoningEffort).
		set("speed", o.Speed).
		set("stop_sequences", o.StopSequences).
		set("temperature", o.Temperature).
		set("thinking", o.Thinking).
		set("tool_choice", o.ToolChoice).
		set("tools", o.Tools).
		set("top_k", o.TopK).
		set("top_p", o.TopP)
	if id := trimSpace(o.UserID); id != "" {
		b["metadata"] = map[string]any{"user_id": id}
	} else {
		b.set("metadata", o.Metadata)
	}
	return b
}

func (c *Client) Messages(ctx context.Context, o MessagesOptions) (*Result, error) {
	var raw map[string]any
	if err := c.post(ctx, target{}, "/messages", MessagesBody(o), &raw); err != nil {
		return nil, err
	}
	res := &Result{
		Raw:       raw,
		Text:      JoinContentBlocks(raw["content"]),
		ToolCalls: contentToolUses(raw["content"]),
		Usage:     usageFrom(raw),
	}
	if sr, ok := raw["stop_reason"].(string); ok {
		res.StopReason = sr
	}
	return res, nil
}

func (c *Client) MessagesStream(ctx context.Context, o MessagesOptions, onDelta func(string)) (*Result, error) {
	b := merge(MessagesBody(o), body{"stream": true})
	resp, err := c.rawPost(ctx, target{}, "/messages", b)
	if err != nil {
		return nil, err
	}
	return consumeSSE(resp, onDelta, pickAnthropicDelta, accumulateAnthropicToolUses)
}

// JoinContentBlocks flattens an Anthropic-style content array into text. The
// field is a plain string on some responses, so both shapes are handled.
func JoinContentBlocks(content any) string {
	if s, ok := content.(string); ok {
		return s
	}
	blocks, ok := content.([]any)
	if !ok {
		return ""
	}
	var out string
	for _, item := range blocks {
		b, _ := item.(map[string]any)
		if b == nil {
			continue
		}
		text, hasText := b["text"].(string)
		if b["type"] == "text" || hasText {
			out += text
		}
	}
	return out
}

func contentToolUses(content any) []ToolCall {
	blocks, ok := content.([]any)
	if !ok {
		return nil
	}
	var out []ToolCall
	for _, item := range blocks {
		b, _ := item.(map[string]any)
		if b == nil || b["type"] != "tool_use" {
			continue
		}
		tc := ToolCall{Type: "tool_use"}
		if id, ok := b["id"].(string); ok {
			tc.ID = id
		}
		if name, ok := b["name"].(string); ok {
			tc.Name = name
		}
		if input, ok := b["input"]; ok {
			if data, err := json.Marshal(input); err == nil {
				tc.Arguments = string(data)
			}
		}
		out = append(out, tc)
	}
	return out
}

// Anthropic streams typed events rather than choice deltas.
func pickAnthropicDelta(event map[string]json.RawMessage) string {
	typ := unmarshalString(event["type"])
	switch typ {
	case "content_block_delta":
		var d struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if raw, ok := event["delta"]; ok && json.Unmarshal(raw, &d) == nil && d.Type == "text_delta" {
			return d.Text
		}
	case "content_block_start":
		// A text block can also arrive whole.
		var cb struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if raw, ok := event["content_block"]; ok && json.Unmarshal(raw, &cb) == nil && cb.Type == "text" {
			return cb.Text
		}
	}
	return ""
}

// accumulateAnthropicToolUses collects tool_use blocks, whose input streams as
// partial JSON on the block's index.
func accumulateAnthropicToolUses(event map[string]json.RawMessage, acc *streamAcc) {
	typ := unmarshalString(event["type"])
	index := 0
	if raw, ok := event["index"]; ok {
		_ = json.Unmarshal(raw, &index)
	}
	switch typ {
	case "content_block_start":
		var cb struct {
			Type string `json:"type"`
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if raw, ok := event["content_block"]; ok && json.Unmarshal(raw, &cb) == nil && cb.Type == "tool_use" {
			tc := acc.toolCall(index)
			tc.Type = "tool_use"
			tc.ID = cb.ID
			tc.Name = cb.Name
		}
	case "content_block_delta":
		var d struct {
			Type        string `json:"type"`
			PartialJSON string `json:"partial_json"`
		}
		if raw, ok := event["delta"]; ok && json.Unmarshal(raw, &d) == nil && d.Type == "input_json_delta" {
			if tc, ok := acc.toolCalls[index]; ok {
				tc.Arguments += d.PartialJSON
			}
		}
	}
}
