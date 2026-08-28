package inference

import (
	"bufio"
	"encoding/json"
	"net/http"
	"strings"
)

// Result is what every conversational surface resolves to, streaming or not.
type Result struct {
	Text         string
	ToolCalls    []ToolCall
	FinishReason string
	StopReason   string
	Usage        *Usage
	// Retrieval is only populated by the agent surface, when a knowledge base
	// contributed to the answer.
	Retrieval map[string]any
	Raw       map[string]any
}

// ToolCall is one function the model wants called. The three surfaces name the
// pieces differently; this is the union.
type ToolCall struct {
	ID   string
	Type string
	Name string
	// Arguments is the JSON the model produced, streamed in fragments and
	// reassembled here.
	Arguments string
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	InputTokens      int `json:"input_tokens"`
	OutputTokens     int `json:"output_tokens"`
}

// Summary renders the token counts for the status line, using whichever pair
// of fields the surface populated.
func (u *Usage) Summary() string {
	if u == nil {
		return ""
	}
	in, out := u.PromptTokens, u.CompletionTokens
	if in == 0 && out == 0 {
		in, out = u.InputTokens, u.OutputTokens
	}
	if in == 0 && out == 0 && u.TotalTokens == 0 {
		return ""
	}
	total := u.TotalTokens
	if total == 0 {
		total = in + out
	}
	return sprintf("tokens: %d in / %d out / %d total", in, out, total)
}

// deltaPicker maps one parsed SSE event to its text delta.
type deltaPicker func(event map[string]json.RawMessage) string

// eventSink accumulates whatever else a surface cares about from an event.
type eventSink func(event map[string]json.RawMessage, acc *streamAcc)

type streamAcc struct {
	text      strings.Builder
	usage     *Usage
	toolCalls map[int]*ToolCall
	order     []int
}

func newStreamAcc() *streamAcc {
	return &streamAcc{toolCalls: map[int]*ToolCall{}}
}

func (a *streamAcc) toolCall(index int) *ToolCall {
	if tc, ok := a.toolCalls[index]; ok {
		return tc
	}
	tc := &ToolCall{Type: "function"}
	a.toolCalls[index] = tc
	a.order = append(a.order, index)
	return tc
}

func (a *streamAcc) result() *Result {
	res := &Result{Text: a.text.String(), Usage: a.usage}
	for _, i := range a.order {
		res.ToolCalls = append(res.ToolCalls, *a.toolCalls[i])
	}
	return res
}

// consumeSSE reads a text/event-stream body, feeding each text delta to
// onDelta. It resolves with the assembled text plus the usage and tool calls
// the stream reported.
func consumeSSE(resp *http.Response, onDelta func(string), pick deltaPicker, sink eventSink) (*Result, error) {
	defer resp.Body.Close()

	acc := newStreamAcc()
	scanner := bufio.NewScanner(resp.Body)
	// A single SSE line can carry a whole content block; the 64K default is
	// not enough for image or long tool-argument payloads.
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			return acc.result(), nil
		}
		var event map[string]json.RawMessage
		if err := json.Unmarshal([]byte(payload), &event); err != nil {
			continue
		}
		// Usage arrives in a trailing event, and Anthropic splits it across two.
		if u := pickUsage(event); u != nil {
			acc.usage = mergeUsage(acc.usage, u)
		}
		if sink != nil {
			sink(event, acc)
		}
		if text := pick(event); text != "" {
			acc.text.WriteString(text)
			if onDelta != nil {
				onDelta(text)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return acc.result(), err
	}
	return acc.result(), nil
}

func pickUsage(event map[string]json.RawMessage) *Usage {
	if raw, ok := event["usage"]; ok {
		var u Usage
		if json.Unmarshal(raw, &u) == nil {
			return &u
		}
	}
	if raw, ok := event["message"]; ok {
		var msg struct {
			Usage *Usage `json:"usage"`
		}
		if json.Unmarshal(raw, &msg) == nil && msg.Usage != nil {
			return msg.Usage
		}
	}
	return nil
}

// mergeUsage keeps whichever counts have arrived so far; an Anthropic stream
// reports input tokens up front and output tokens at the end.
func mergeUsage(into, from *Usage) *Usage {
	if into == nil {
		copy := *from
		return &copy
	}
	if from.PromptTokens > 0 {
		into.PromptTokens = from.PromptTokens
	}
	if from.CompletionTokens > 0 {
		into.CompletionTokens = from.CompletionTokens
	}
	if from.TotalTokens > 0 {
		into.TotalTokens = from.TotalTokens
	}
	if from.InputTokens > 0 {
		into.InputTokens = from.InputTokens
	}
	if from.OutputTokens > 0 {
		into.OutputTokens = from.OutputTokens
	}
	return into
}

func unmarshalString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return ""
}
