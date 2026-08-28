package tui

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nexusriot/do-droplets-tui/internal/inference"
)

func TestParseAIParams(t *testing.T) {
	p, err := parseAIParams(`temperature=0.2 max_tokens=800 stop="END OF LINE" user=me`)
	if err != nil {
		t.Fatalf("parseAIParams: %v", err)
	}
	if p.str("user") != "me" {
		t.Errorf("user = %q", p.str("user"))
	}
	if v := p.num("temperature"); v == nil || *v != 0.2 {
		t.Errorf("temperature = %v", v)
	}
	if v := p.int("max_tokens"); v == nil || *v != 800 {
		t.Errorf("max_tokens = %v", v)
	}
	// A quoted value keeps its spaces.
	if p.str("stop") != "END OF LINE" {
		t.Errorf("stop = %q", p.str("stop"))
	}
	// A key nobody typed stays unset rather than becoming a zero value.
	if p.num("top_p") != nil || p.int("seed") != nil || p.bool("logprobs") != nil {
		t.Error("absent parameters must read as nil")
	}
}

func TestParseAIParamsRejectsBareWords(t *testing.T) {
	if _, err := parseAIParams("temperature"); err == nil {
		t.Fatal("a bare word is not a key=value pair and should be reported")
	}
}

func TestParseAIParamsReadsFileValues(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tools.json")
	if err := os.WriteFile(path, []byte(`[{"type":"function"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := parseAIParams("tools=@" + path)
	if err != nil {
		t.Fatalf("parseAIParams: %v", err)
	}
	tools := p.jsonList("tools")
	if len(tools) != 1 {
		t.Errorf("tools = %#v", tools)
	}
	if _, err := parseAIParams("tools=@/no/such/file.json"); err == nil {
		t.Error("an unreadable @file must be reported")
	}
}

func TestAIParamsBool(t *testing.T) {
	p, _ := parseAIParams("a=yes b=no c=1 d=false")
	for key, want := range map[string]bool{"a": true, "b": false, "c": true, "d": false} {
		got := p.bool(key)
		if got == nil || *got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
}

func TestApplyChatCarriesTheDocumentedParameters(t *testing.T) {
	p, err := parseAIParams(`temperature=0.5 top_p=0.9 seed=7 n=2 presence_penalty=0.1 ` +
		`frequency_penalty=0.2 max_tokens=64 reasoning_effort=high stop=a,b user=u ` +
		`tool_choice=auto k=3 retrieval_method=rewrite`)
	if err != nil {
		t.Fatalf("parseAIParams: %v", err)
	}
	var o inference.ChatOptions
	p.applyChat(&o)

	if o.Temperature == nil || *o.Temperature != 0.5 {
		t.Errorf("temperature = %v", o.Temperature)
	}
	if o.Seed == nil || *o.Seed != 7 || o.N == nil || *o.N != 2 {
		t.Errorf("seed/n = %v/%v", o.Seed, o.N)
	}
	if !reflect.DeepEqual(o.Stop, []string{"a", "b"}) {
		t.Errorf("stop = %#v", o.Stop)
	}
	if o.ToolChoice != "auto" {
		t.Errorf("tool_choice = %#v", o.ToolChoice)
	}
	if o.ReasoningEffort != "high" || o.User != "u" || o.RetrievalMethod != "rewrite" {
		t.Errorf("options = %+v", o)
	}
	if o.K == nil || *o.K != 3 {
		t.Errorf("k = %v", o.K)
	}

	// The resulting body must not carry keys the user never set.
	b := inference.ChatBody(o)
	for _, key := range []string{"logit_bias", "metadata", "tools", "top_logprobs", "logprobs"} {
		if _, ok := b[key]; ok {
			t.Errorf("%s should be absent", key)
		}
	}
}

func TestApplyMessagesAndResponses(t *testing.T) {
	p, _ := parseAIParams(`max_tokens=32 top_k=5 speed=fast stop_sequences=x,y ` +
		`max_output_tokens=99 user_id=u1`)

	var m inference.MessagesOptions
	p.applyMessages(&m)
	if m.MaxTokens == nil || *m.MaxTokens != 32 || m.TopK == nil || *m.TopK != 5 {
		t.Errorf("messages options = %+v", m)
	}
	if m.Speed != "fast" || !reflect.DeepEqual(m.StopSequences, []string{"x", "y"}) {
		t.Errorf("messages options = %+v", m)
	}
	if m.UserID != "u1" {
		t.Errorf("user_id = %q", m.UserID)
	}

	var r inference.ResponsesOptions
	p.applyResponses(&r)
	if r.MaxOutputTokens == nil || *r.MaxOutputTokens != 99 {
		t.Errorf("responses options = %+v", r)
	}
}

func TestAISurfacesAreDistinct(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range aiSurfaces {
		if s.name == "" || s.help == "" {
			t.Errorf("surface %+v is incomplete", s)
		}
		if seen[s.name] {
			t.Errorf("duplicate surface %q", s.name)
		}
		seen[s.name] = true
	}
	// The conversational four are the ones that stream.
	streaming := 0
	for _, s := range aiSurfaces {
		if s.streams {
			streaming++
		}
	}
	if streaming != 4 {
		t.Errorf("%d streaming surfaces, want 4 (chat, messages, responses, agent)", streaming)
	}
}

func TestSplitParamsKeepsQuotedValues(t *testing.T) {
	got := splitParams(`a=1  b="two words" c=3`)
	want := []string{"a=1", "b=two words", "c=3"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}
