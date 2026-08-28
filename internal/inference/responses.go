package inference

import (
	"context"
	"encoding/json"
)

// The Responses API. Its input is free-form (a string or a structured array)
// and its output nests text under output[].content[].

type ResponsesOptions struct {
	Model           string
	Input           any
	Instructions    string
	MaxOutputTokens *int
	Metadata        map[string]any
	Stop            []string
	Temperature     *float64
	ToolChoice      any
	Tools           []any
	TopP            *float64
	User            string
	IncludeUsage    *bool
}

func ResponsesBody(o ResponsesOptions) body {
	model := o.Model
	if model == "" {
		model = DefaultResponsesModel
	}
	return body{"model": model, "input": o.Input}.
		set("instructions", o.Instructions).
		set("max_output_tokens", o.MaxOutputTokens).
		set("metadata", o.Metadata).
		set("stop", o.Stop).
		set("temperature", o.Temperature).
		set("tool_choice", o.ToolChoice).
		set("tools", o.Tools).
		set("top_p", o.TopP).
		set("user", o.User)
}

func (c *Client) Responses(ctx context.Context, o ResponsesOptions) (*Result, error) {
	var raw map[string]any
	if err := c.post(ctx, target{}, "/responses", ResponsesBody(o), &raw); err != nil {
		return nil, err
	}
	return &Result{
		Raw:       raw,
		Text:      ExtractResponseText(raw),
		ToolCalls: responseToolCalls(raw),
		Usage:     usageFrom(raw),
	}, nil
}

func (c *Client) ResponsesStream(ctx context.Context, o ResponsesOptions, onDelta func(string)) (*Result, error) {
	b := merge(ResponsesBody(o), streamFlags(o.IncludeUsage))
	resp, err := c.rawPost(ctx, target{}, "/responses", b)
	if err != nil {
		return nil, err
	}
	return consumeSSE(resp, onDelta, pickResponsesDelta, accumulateOpenAIToolCalls)
}

// ExtractResponseText pulls the reply out of a Responses payload, preferring
// the convenience field when the executor provides it.
func ExtractResponseText(raw map[string]any) string {
	if raw == nil {
		return ""
	}
	if s, ok := raw["output_text"].(string); ok && s != "" {
		return s
	}
	var out string
	items, _ := raw["output"].([]any)
	for _, item := range items {
		m, _ := item.(map[string]any)
		if m == nil {
			continue
		}
		contents, _ := m["content"].([]any)
		for _, c := range contents {
			cm, _ := c.(map[string]any)
			if cm == nil {
				continue
			}
			if text, ok := cm["text"].(string); ok {
				out += text
			}
		}
	}
	if out != "" {
		return out
	}
	// Some executors answer in the chat-completions shape instead.
	choices, _ := raw["choices"].([]any)
	if len(choices) > 0 {
		if choice, ok := choices[0].(map[string]any); ok {
			if msg, ok := choice["message"].(map[string]any); ok {
				if text, ok := msg["content"].(string); ok {
					return text
				}
			}
		}
	}
	return ""
}

// responseToolCalls reads the function_call items out of the output array.
func responseToolCalls(raw map[string]any) []ToolCall {
	items, _ := raw["output"].([]any)
	var out []ToolCall
	for _, item := range items {
		m, _ := item.(map[string]any)
		if m == nil || m["type"] != "function_call" {
			continue
		}
		tc := ToolCall{Type: "function"}
		if id, ok := m["call_id"].(string); ok {
			tc.ID = id
		} else if id, ok := m["id"].(string); ok {
			tc.ID = id
		}
		if name, ok := m["name"].(string); ok {
			tc.Name = name
		}
		if args, ok := m["arguments"].(string); ok {
			tc.Arguments = args
		}
		out = append(out, tc)
	}
	return out
}

// The Responses API streams typed events; only the text deltas matter here.
func pickResponsesDelta(event map[string]json.RawMessage) string {
	typ := unmarshalString(event["type"])
	if raw, ok := event["delta"]; ok {
		if s := unmarshalString(raw); s != "" && (typ == "response.output_text.delta" || typ == "") {
			return s
		}
		if s := unmarshalString(raw); s != "" && typ != "" {
			return s
		}
	}
	return pickOpenAIDelta(event)
}
