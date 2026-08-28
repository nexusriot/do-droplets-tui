package inference

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestWithSystemPrepends(t *testing.T) {
	msgs := []ChatMessage{{Role: "user", Content: "hi"}}
	got := WithSystem(msgs, "  be brief  ")
	if len(got) != 2 || got[0].Role != "system" || got[0].Content != "be brief" {
		t.Fatalf("got %+v", got)
	}
	// An empty prompt changes nothing.
	if got := WithSystem(msgs, "   "); len(got) != 1 {
		t.Errorf("got %+v", got)
	}
	// A conversation that already opens with a system turn is left alone.
	existing := []ChatMessage{{Role: "system", Content: "keep me"}, {Role: "user", Content: "hi"}}
	if got := WithSystem(existing, "replace me"); len(got) != 2 || got[0].Content != "keep me" {
		t.Errorf("got %+v", got)
	}
}

func TestChatBodyOmitsUnsetParameters(t *testing.T) {
	b := ChatBody(ChatOptions{
		Model:       "llama",
		Messages:    []ChatMessage{{Role: "user", Content: "hi"}},
		Temperature: Float(0),
		MaxTokens:   Int(256),
	})
	// A zero temperature is a real value and must be sent.
	if b["temperature"] != float64(0) {
		t.Errorf("temperature = %#v, want 0", b["temperature"])
	}
	if b["max_tokens"] != 256 {
		t.Errorf("max_tokens = %#v", b["max_tokens"])
	}
	for _, key := range []string{"top_p", "seed", "stop", "tools", "user", "logprobs"} {
		if _, ok := b[key]; ok {
			t.Errorf("%s must be omitted when untouched", key)
		}
	}
}

func TestServerlessChatBodyFillsInAModel(t *testing.T) {
	b := serverlessChatBody(ChatOptions{Messages: []ChatMessage{{Role: "user", Content: "hi"}}})
	if b["model"] != DefaultChatModel {
		t.Errorf("model = %v, want %q — serverless rejects a request with no model", b["model"], DefaultChatModel)
	}
	// The agent surface must not have one forced on it: a deployed agent picks
	// its own.
	if b := ChatBody(ChatOptions{Messages: nil}); b["model"] != nil {
		t.Errorf("model = %v, want it absent", b["model"])
	}
}

func TestMessagesBodyRequiresMaxTokens(t *testing.T) {
	b := MessagesBody(MessagesOptions{Messages: []ChatMessage{{Role: "user", Content: "hi"}}})
	if b["max_tokens"] != 1024 {
		t.Errorf("max_tokens = %#v, want the 1024 default this API requires", b["max_tokens"])
	}
	if b["model"] != DefaultMessagesModel {
		t.Errorf("model = %v", b["model"])
	}
	b = MessagesBody(MessagesOptions{MaxTokens: Int(50)})
	if b["max_tokens"] != 50 {
		t.Errorf("max_tokens = %#v", b["max_tokens"])
	}
}

func TestMessagesBodyUserIDBecomesMetadata(t *testing.T) {
	b := MessagesBody(MessagesOptions{UserID: "u-1"})
	meta, ok := b["metadata"].(map[string]any)
	if !ok || meta["user_id"] != "u-1" {
		t.Errorf("metadata = %#v", b["metadata"])
	}
}

func TestAgentChatBodyAddsRetrievalKnobs(t *testing.T) {
	b := AgentChatBody(ChatOptions{
		Messages:             []ChatMessage{{Role: "user", Content: "hi"}},
		K:                    Int(5),
		RetrievalMethod:      "rewrite",
		IncludeRetrievalInfo: Bool(true),
	})
	if b["k"] != 5 || b["retrieval_method"] != "rewrite" || b["include_retrieval_info"] != true {
		t.Errorf("body = %#v", b)
	}
}

func TestStreamFlags(t *testing.T) {
	b := streamFlags(nil)
	if b["stream"] != true {
		t.Error("stream must be set")
	}
	if _, ok := b["stream_options"]; !ok {
		t.Error("usage should be requested by default so a streamed reply can still report tokens")
	}
	if _, ok := streamFlags(Bool(false))["stream_options"]; ok {
		t.Error("include_usage=false must drop stream_options")
	}
}

func TestJoinContentBlocks(t *testing.T) {
	blocks := []any{
		map[string]any{"type": "text", "text": "Hello "},
		map[string]any{"type": "tool_use", "name": "lookup"},
		map[string]any{"type": "text", "text": "world"},
	}
	if got := JoinContentBlocks(blocks); got != "Hello world" {
		t.Errorf("got %q", got)
	}
	if got := JoinContentBlocks("plain"); got != "plain" {
		t.Errorf("got %q", got)
	}
	if got := JoinContentBlocks(nil); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestContentToolUses(t *testing.T) {
	calls := contentToolUses([]any{
		map[string]any{"type": "tool_use", "id": "t1", "name": "lookup", "input": map[string]any{"q": "x"}},
	})
	if len(calls) != 1 || calls[0].Name != "lookup" || calls[0].ID != "t1" {
		t.Fatalf("calls = %+v", calls)
	}
	var input map[string]any
	if err := json.Unmarshal([]byte(calls[0].Arguments), &input); err != nil || input["q"] != "x" {
		t.Errorf("arguments = %q (%v)", calls[0].Arguments, err)
	}
}

func TestExtractResponseText(t *testing.T) {
	// The convenience field wins when present.
	if got := ExtractResponseText(map[string]any{"output_text": "quick"}); got != "quick" {
		t.Errorf("got %q", got)
	}
	// Otherwise the nested output[].content[] is assembled.
	nested := map[string]any{"output": []any{
		map[string]any{"content": []any{
			map[string]any{"text": "a"},
			map[string]any{"text": "b"},
		}},
	}}
	if got := ExtractResponseText(nested); got != "ab" {
		t.Errorf("got %q", got)
	}
	// Some executors answer in the chat-completions shape instead.
	chatShaped := map[string]any{"choices": []any{
		map[string]any{"message": map[string]any{"content": "fallback"}},
	}}
	if got := ExtractResponseText(chatShaped); got != "fallback" {
		t.Errorf("got %q", got)
	}
}

func TestAgentBase(t *testing.T) {
	got, err := AgentBase("https://agent.example.com/")
	if err != nil || got != "https://agent.example.com/api/v1" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := AgentBase(""); err == nil {
		t.Error("an empty endpoint must be reported, not silently posted to the serverless host")
	}
	if _, err := AgentBase("agent.example.com"); err == nil {
		t.Error("a scheme-less endpoint must be rejected")
	}
}

func TestParseTagCSV(t *testing.T) {
	got := ParseTagCSV("a=1, b = 2 ,,=3,c")
	want := []InvocationTag{{Key: "a", Value: "1"}, {Key: "b", Value: "2"}, {Key: "c", Value: ""}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseHelpersTreatEmptyAsUnset(t *testing.T) {
	if ParseFloat("") != nil || ParseInt("  ") != nil {
		t.Error("an empty field means \"not set\", not zero")
	}
	if v := ParseInt("0"); v == nil || *v != 0 {
		t.Error("an explicit 0 is a real value")
	}
	if v := ParseFloat("0.5"); v == nil || *v != 0.5 {
		t.Errorf("got %v", v)
	}
}

func TestSplitCSV(t *testing.T) {
	if got := SplitCSV("  "); got != nil {
		t.Errorf("an empty list must be nil so the field is omitted, got %#v", got)
	}
	if got := SplitCSV("a, b ,,c"); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("got %#v", got)
	}
}

func TestUsageSummary(t *testing.T) {
	var nilUsage *Usage
	if nilUsage.Summary() != "" {
		t.Error("a nil usage must render as nothing, not panic")
	}
	u := &Usage{PromptTokens: 10, CompletionTokens: 5}
	if got := u.Summary(); got != "tokens: 10 in / 5 out / 15 total" {
		t.Errorf("got %q", got)
	}
	// Anthropic reports the same thing under different names.
	a := &Usage{InputTokens: 3, OutputTokens: 4}
	if got := a.Summary(); got != "tokens: 3 in / 4 out / 7 total" {
		t.Errorf("got %q", got)
	}
}
