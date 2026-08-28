package inference

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newTestClient points a client at a local server standing in for the
// inference host.
func newTestClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := New("test-key", srv.URL)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c, srv
}

func TestNewRequiresKey(t *testing.T) {
	if _, err := New("   ", ""); err == nil {
		t.Fatal("an empty model access key must be reported at construction")
	}
	c, err := New("k", "")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if c.BaseURL() != DefaultBaseURL {
		t.Errorf("BaseURL = %q", c.BaseURL())
	}
	// A trailing slash would double up against the "/chat/completions" path.
	c, _ = New("k", "https://example.com/v1/")
	if c.BaseURL() != "https://example.com/v1" {
		t.Errorf("BaseURL = %q", c.BaseURL())
	}
}

func TestChatSendsBearerAndParsesReply(t *testing.T) {
	var gotAuth, gotPath string
	var gotBody map[string]any
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		json.NewDecoder(r.Body).Decode(&gotBody)
		io.WriteString(w, `{"choices":[{"message":{"content":"hello","tool_calls":[
			{"id":"t1","type":"function","function":{"name":"f","arguments":"{}"}}]},
			"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`)
	})

	res, err := c.Chat(context.Background(), ChatOptions{
		Messages:     []ChatMessage{{Role: "user", Content: "hi"}},
		SystemPrompt: "be brief",
	})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if gotPath != "/chat/completions" {
		t.Errorf("path = %q", gotPath)
	}
	msgs, _ := gotBody["messages"].([]any)
	if len(msgs) != 2 {
		t.Errorf("the system prompt should have been prepended, got %d message(s)", len(msgs))
	}
	if res.Text != "hello" || res.FinishReason != "stop" {
		t.Errorf("res = %+v", res)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].Name != "f" {
		t.Errorf("tool calls = %+v", res.ToolCalls)
	}
	if res.Usage == nil || res.Usage.PromptTokens != 3 {
		t.Errorf("usage = %+v", res.Usage)
	}
}

func TestChatSurfacesAPIErrorMessage(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":{"message":"model not found"}}`)
	})
	_, err := c.Chat(context.Background(), ChatOptions{})
	if err == nil || !strings.Contains(err.Error(), "model not found") {
		t.Fatalf("err = %v, want the API's own message", err)
	}
}

func TestChatStreamAssemblesDeltasAndToolCalls(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, line := range []string{
			`data: {"choices":[{"delta":{"content":"Hel"}}]}`,
			`data: {"choices":[{"delta":{"content":"lo"}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"t1","type":"function","function":{"name":"lookup","arguments":"{\"a\":"}}]}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"1}"}}]}}]}`,
			`data: {"usage":{"prompt_tokens":7,"completion_tokens":2}}`,
			`data: [DONE]`,
		} {
			io.WriteString(w, line+"\n\n")
		}
	})

	var deltas []string
	res, err := c.ChatStream(context.Background(), ChatOptions{
		Messages: []ChatMessage{{Role: "user", Content: "hi"}},
	}, func(d string) { deltas = append(deltas, d) })
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if res.Text != "Hello" {
		t.Errorf("text = %q", res.Text)
	}
	if strings.Join(deltas, "") != "Hello" {
		t.Errorf("deltas = %v", deltas)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].Arguments != `{"a":1}` {
		t.Errorf("tool calls = %+v — fragments must be reassembled", res.ToolCalls)
	}
	if res.Usage == nil || res.Usage.PromptTokens != 7 {
		t.Errorf("usage = %+v", res.Usage)
	}
}

func TestMessagesStreamHandlesTypedEvents(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		for _, line := range []string{
			`data: {"type":"message_start","message":{"usage":{"input_tokens":11}}}`,
			`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hi"}}`,
			`data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"t1","name":"go"}}`,
			`data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"x\":2}"}}`,
			`data: {"type":"message_delta","usage":{"output_tokens":4}}`,
			`data: [DONE]`,
		} {
			io.WriteString(w, line+"\n\n")
		}
	})

	res, err := c.MessagesStream(context.Background(), MessagesOptions{}, nil)
	if err != nil {
		t.Fatalf("MessagesStream: %v", err)
	}
	if res.Text != "Hi" {
		t.Errorf("text = %q", res.Text)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].Name != "go" || res.ToolCalls[0].Arguments != `{"x":2}` {
		t.Errorf("tool calls = %+v", res.ToolCalls)
	}
	// Anthropic splits usage across two events; both halves must survive.
	if res.Usage == nil || res.Usage.InputTokens != 11 || res.Usage.OutputTokens != 4 {
		t.Errorf("usage = %+v", res.Usage)
	}
}

func TestResponsesStreamPicksTextDeltas(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		for _, line := range []string{
			`data: {"type":"response.output_text.delta","delta":"one "}`,
			`data: {"type":"response.output_text.delta","delta":"two"}`,
			`data: [DONE]`,
		} {
			io.WriteString(w, line+"\n\n")
		}
	})
	res, err := c.ResponsesStream(context.Background(), ResponsesOptions{Input: "x"}, nil)
	if err != nil {
		t.Fatalf("ResponsesStream: %v", err)
	}
	if res.Text != "one two" {
		t.Errorf("text = %q", res.Text)
	}
}

func TestEmbedRequiresInput(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {})
	if _, err := c.Embed(context.Background(), EmbedOptions{Input: []string{"", "  "}}); err == nil {
		t.Fatal("an all-blank input must be refused before the request goes out")
	}
}

func TestEmbedReportsDimensions(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"model":"qwen","data":[{"index":0,"embedding":[0.1,0.2,0.3]}],"usage":{"prompt_tokens":4}}`)
	})
	res, err := c.Embed(context.Background(), EmbedOptions{Input: []string{"hello"}})
	if err != nil {
		t.Fatalf("Embed: %v", err)
	}
	if len(res.Vectors) != 1 || res.Vectors[0].Dimensions != 3 {
		t.Errorf("vectors = %+v", res.Vectors)
	}
}

func TestGenerateImagesRequiresPrompt(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {})
	if _, err := c.GenerateImages(context.Background(), ImageOptions{}); err == nil {
		t.Fatal("an empty prompt must be refused")
	}
}

func TestSaveImagesWritesBase64(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {})
	dir := t.TempDir()
	// "hi" base64-encoded.
	paths, err := c.SaveImages(context.Background(), []GeneratedImage{{B64: "aGk="}}, func(i int) string {
		return filepath.Join(dir, "out.png")
	})
	if err != nil {
		t.Fatalf("SaveImages: %v", err)
	}
	data, err := os.ReadFile(paths[0])
	if err != nil || string(data) != "hi" {
		t.Errorf("file = %q (%v)", data, err)
	}
}

func TestAsyncInvokeUsesModelID(t *testing.T) {
	var got map[string]any
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		io.WriteString(w, `{"invocation_id":"i1"}`)
	})
	if _, err := c.AsyncInvoke(context.Background(), AsyncInvokeOptions{
		ModelID: "fal-image",
		Input:   map[string]any{"prompt": "a cat"},
	}); err != nil {
		t.Fatalf("AsyncInvoke: %v", err)
	}
	// `model` is silently ignored by this endpoint; the field has to be model_id.
	if got["model_id"] != "fal-image" {
		t.Errorf("body = %#v", got)
	}
	if _, err := c.AsyncInvoke(context.Background(), AsyncInvokeOptions{}); err == nil {
		t.Error("a missing model must be caught locally")
	}
}

func TestCreateBatchFileRejectsNonJSONL(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {})
	if _, err := c.CreateBatchFile(context.Background(), "requests.json"); err == nil {
		t.Fatal("only .jsonl is accepted as batch input")
	}
}

func TestCreateBatchRequiresIdempotencyKey(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {})
	_, err := c.CreateBatch(context.Background(), CreateBatchOptions{FileID: "f1"})
	if err == nil || !strings.Contains(err.Error(), "request_id") {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateBatchEndpointOnlyForOpenAI(t *testing.T) {
	var got map[string]any
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		io.WriteString(w, `{"batch_id":"b1","status":"queued"}`)
	})
	if _, err := c.CreateBatch(context.Background(), CreateBatchOptions{
		FileID: "f1", Provider: "anthropic", RequestID: "r1",
	}); err != nil {
		t.Fatalf("CreateBatch: %v", err)
	}
	if _, ok := got["endpoint"]; ok {
		t.Error("the anthropic provider rejects a request that carries an endpoint")
	}

	if _, err := c.CreateBatch(context.Background(), CreateBatchOptions{
		FileID: "f1", Provider: "openai", RequestID: "r1",
	}); err != nil {
		t.Fatalf("CreateBatch: %v", err)
	}
	if got["endpoint"] != "/v1/chat/completions" {
		t.Errorf("endpoint = %v, want the default", got["endpoint"])
	}
}

func TestSubmitBatchRunsAllThreeHops(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "requests.jsonl")
	if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var seen []string
	var uploadURL string
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	uploadURL = srv.URL + "/upload"

	mux.HandleFunc("/batches/files", func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, "declare")
		io.WriteString(w, `{"file_id":"f1","upload_url":"`+uploadURL+`"}`)
	})
	mux.HandleFunc("/upload", func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, "upload:"+r.Method)
	})
	mux.HandleFunc("/batches", func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, "create")
		io.WriteString(w, `{"batch_id":"b1","status":"queued","request_counts":{"total":1}}`)
	})

	c, err := New("k", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.SubmitBatch(context.Background(), path, CreateBatchOptions{RequestID: "r1"})
	if err != nil {
		t.Fatalf("SubmitBatch: %v", err)
	}
	if b.BatchID != "b1" || b.Total != 1 {
		t.Errorf("batch = %+v", b)
	}
	want := []string{"declare", "upload:PUT", "create"}
	if strings.Join(seen, ",") != strings.Join(want, ",") {
		t.Errorf("hops = %v, want %v", seen, want)
	}
}

func TestListBatchesAcceptsEitherEnvelope(t *testing.T) {
	for _, envelope := range []string{
		`{"batches":[{"batch_id":"b1","status":"done"}]}`,
		`{"data":[{"id":"b1","status":"done"}]}`,
	} {
		body := envelope
		c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, body)
		})
		rows, err := c.ListBatches(context.Background())
		if err != nil {
			t.Fatalf("ListBatches: %v", err)
		}
		if len(rows) != 1 || rows[0].BatchID != "b1" {
			t.Errorf("%s -> %+v", envelope, rows)
		}
	}
}

func TestAgentChatUsesAgentHostAndKey(t *testing.T) {
	var gotAuth, gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"retrieval":{"objects":1}}`)
	}))
	t.Cleanup(srv.Close)

	c, err := New("serverless-key", "https://unused.example.com/v1")
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.AgentChat(context.Background(), ChatOptions{
		Messages: []ChatMessage{{Role: "user", Content: "hi"}},
		AgentURL: srv.URL,
		AgentKey: "agent-key",
	})
	if err != nil {
		t.Fatalf("AgentChat: %v", err)
	}
	if gotAuth != "Bearer agent-key" {
		t.Errorf("Authorization = %q — the agent has its own key", gotAuth)
	}
	if gotPath != "/api/v1/chat/completions" {
		t.Errorf("path = %q", gotPath)
	}
	if gotQuery != "agent=true" {
		t.Errorf("query = %q — agent completion behaviour needs agent=true", gotQuery)
	}
	if res.Retrieval == nil {
		t.Error("retrieval info should be carried through")
	}
}

func TestListModelsSorts(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":[{"id":"zeta"},{"id":"alpha"}]}`)
	})
	models, err := c.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 2 || models[0].ID != "alpha" {
		t.Errorf("models = %+v", models)
	}
}
