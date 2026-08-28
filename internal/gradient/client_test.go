package gradient

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// fakeTransport records what the client sent and replays canned responses.
type fakeTransport struct {
	// calls records "METHOD path" in order.
	calls  []string
	bodies []any
	// responses is keyed by "METHOD path".
	responses map[string]any
	lists     map[string][]json.RawMessage
	err       error
}

func newFake() *fakeTransport {
	return &fakeTransport{
		responses: map[string]any{},
		lists:     map[string][]json.RawMessage{},
	}
}

func (f *fakeTransport) Request(_ context.Context, method, path string, body, out any) error {
	key := method + " " + path
	f.calls = append(f.calls, key)
	f.bodies = append(f.bodies, body)
	if f.err != nil {
		return f.err
	}
	resp, ok := f.responses[key]
	if !ok || out == nil {
		return nil
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

func (f *fakeTransport) ListAll(_ context.Context, path, key string) ([]json.RawMessage, error) {
	f.calls = append(f.calls, "LIST "+path+" ["+key+"]")
	if f.err != nil {
		return nil, f.err
	}
	return f.lists[path], nil
}

func (f *fakeTransport) lastBody() map[string]any {
	if len(f.bodies) == 0 {
		return nil
	}
	switch b := f.bodies[len(f.bodies)-1].(type) {
	case body:
		return map[string]any(b)
	case map[string]any:
		return b
	default:
		return nil
	}
}

func raws(t *testing.T, values ...any) []json.RawMessage {
	t.Helper()
	out := make([]json.RawMessage, 0, len(values))
	for _, v := range values {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshalling fixture: %v", err)
		}
		out = append(out, data)
	}
	return out
}

func TestBodyDropsUnsetFields(t *testing.T) {
	b := body{}.
		setStr("name", "  agent  ").
		setStr("region", "   ").
		setStrs("tags", nil).
		setStrs("kb", []string{"a"}).
		setInt("budget", 0).
		setInt("tokens", 12).
		setBool("web_search", nil).
		setBool("web_fetch", Bool(false)).
		setAny("schema", nil)

	want := map[string]any{
		"name":      "agent",
		"kb":        []string{"a"},
		"tokens":    12,
		"web_fetch": false,
	}
	if !reflect.DeepEqual(map[string]any(b), want) {
		t.Errorf("body = %#v, want %#v", b, want)
	}
}

func TestProviderSeg(t *testing.T) {
	for in, want := range map[string]string{
		"anthropic": "anthropic",
		"Anthropic": "anthropic",
		"openai":    "openai",
		"open_ai":   "openai",
	} {
		got, err := providerSeg(in)
		if err != nil || got != want {
			t.Errorf("providerSeg(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := providerSeg("gemini"); err == nil {
		t.Error("an unknown provider must be rejected rather than guessed")
	}
}

func TestCreateAgentRequiresName(t *testing.T) {
	c := New(newFake())
	if _, err := c.CreateAgent(context.Background(), CreateAgentReq{Instruction: "hi"}); err == nil {
		t.Fatal("a nameless agent should be refused before the request goes out")
	}
}

func TestCreateAgentSendsOnlySetFields(t *testing.T) {
	f := newFake()
	f.responses["POST /gen-ai/agents"] = map[string]any{
		"agent": map[string]any{"uuid": "u1", "name": "bot"},
	}
	c := New(f)

	got, err := c.CreateAgent(context.Background(), CreateAgentReq{
		Name:                "bot",
		Instruction:         "be helpful",
		ModelUUID:           "m1",
		Region:              "",
		ThinkingTokenBudget: 0,
		WebSearchEnabled:    Bool(true),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.UUID != "u1" || got.Name != "bot" {
		t.Errorf("row = %+v", got)
	}
	b := f.lastBody()
	if _, ok := b["region"]; ok {
		t.Error("an empty region must be omitted, not sent as \"\"")
	}
	if _, ok := b["thinking_token_budget"]; ok {
		t.Error("a zero thinking budget must be omitted")
	}
	if b["web_search_enabled"] != true {
		t.Errorf("web_search_enabled = %v", b["web_search_enabled"])
	}
}

func TestSetVectorDatabaseTagsSendsEmptyArray(t *testing.T) {
	f := newFake()
	c := New(f)
	// PUT replaces the whole set, so clearing the tags means sending [], not
	// omitting the field.
	if err := c.SetVectorDatabaseTags(context.Background(), "db1", nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b := f.lastBody()
	tags, ok := b["tags"].([]string)
	if !ok || len(tags) != 0 {
		t.Errorf("tags = %#v, want an empty slice", b["tags"])
	}
}

func TestMoveAgentsToWorkspaceSendsEmptyArray(t *testing.T) {
	f := newFake()
	c := New(f)
	if err := c.MoveAgentsToWorkspace(context.Background(), "w1", nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	agents, ok := f.lastBody()["agent_uuids"].([]string)
	if !ok || len(agents) != 0 {
		t.Errorf("agent_uuids = %#v, want an empty slice", f.lastBody()["agent_uuids"])
	}
}

func TestListAgentsOnlyDeployedQuery(t *testing.T) {
	f := newFake()
	c := New(f)
	if _, err := c.ListAgents(context.Background(), true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(f.calls[0], "only_deployed=true") {
		t.Errorf("call = %q", f.calls[0])
	}
}

func TestListKnowledgeBases(t *testing.T) {
	f := newFake()
	f.lists["/gen-ai/knowledge_bases"] = raws(t, map[string]any{
		"uuid": "kb1", "name": "docs", "region": "tor1",
		"last_indexing_job": map[string]any{"status": "DONE", "finished_at": "2026-08-01T00:00:00Z"},
	})
	rows, err := New(f).ListKnowledgeBases(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rows) != 1 || rows[0].LastIndexingJobStatus != "DONE" || rows[0].LastIndexedAt == "" {
		t.Errorf("rows = %+v", rows)
	}
}

func TestResizeVectorDatabaseRequiresSize(t *testing.T) {
	if err := New(newFake()).ResizeVectorDatabase(context.Background(), "db", "  "); err == nil {
		t.Fatal("an empty size should be refused")
	}
}

func TestCreateDedicatedInferenceValidatesSpec(t *testing.T) {
	c := New(newFake())
	ctx := context.Background()
	cases := []map[string]any{
		{},
		{"name": "d1"},
		{"name": "d1", "region": "tor1"},
	}
	for i, spec := range cases {
		if _, err := c.CreateDedicatedInference(ctx, CreateDedicatedReq{Spec: spec}); err == nil {
			t.Errorf("case %d: incomplete spec %v should be refused", i, spec)
		}
	}
	f := newFake()
	f.responses["POST /dedicated-inferences"] = map[string]any{"dedicated_inference": map[string]any{"id": "d1"}}
	out, err := New(f).CreateDedicatedInference(ctx, CreateDedicatedReq{Spec: map[string]any{
		"name": "d1", "region": "tor1",
		"model_deployments": []any{map[string]any{"model_slug": "llama"}},
	}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["id"] != "d1" {
		t.Errorf("out = %v", out)
	}
}

func TestQueryString(t *testing.T) {
	if got := queryString([2]string{"a", ""}, [2]string{"b", ""}); got != "" {
		t.Errorf("all-empty query should be omitted entirely, got %q", got)
	}
	if got := queryString([2]string{"start", "x"}, [2]string{"stop", ""}); got != "?start=x" {
		t.Errorf("got %q", got)
	}
}

func TestEncEscapesSegments(t *testing.T) {
	if got := enc(" a/b "); got != "a%2Fb" {
		t.Errorf("enc = %q — a slash in an id must not open a new path segment", got)
	}
}

func TestErrorsPropagate(t *testing.T) {
	f := newFake()
	f.err = fmt.Errorf("boom")
	if _, err := New(f).ListAgents(context.Background(), false); err == nil {
		t.Fatal("a transport error must reach the caller")
	}
}
