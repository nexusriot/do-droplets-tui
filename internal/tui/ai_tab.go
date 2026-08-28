package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nexusriot/do-droplets-tui/internal/inference"
)

// The inference playground. Every data-plane surface DigitalOcean serves is
// reachable from this one tab: the three conversational APIs, a deployed
// agent, embeddings, image generation and async invoke. The four
// conversational ones stream.
//
// A terminal has no room for a form per documented parameter, so the
// parameters go in one `key=value` line — `temperature=0.2 max_tokens=800
// tools=@tools.json`. That reaches the same full parameter set the Electron
// app spreads across a panel, without forty inputs.

type aiSurface struct {
	name    string
	streams bool
	help    string
}

var aiSurfaces = []aiSurface{
	{"chat", true, "OpenAI-compatible /chat/completions"},
	{"messages", true, "Anthropic-shaped /messages"},
	{"responses", true, "/responses"},
	{"agent", true, "a deployed Gradient agent, on its own endpoint"},
	{"embeddings", false, "/embeddings — prompt lines become the input rows"},
	{"images", false, "/images/generations — prompt is the image prompt"},
	{"async-invoke", false, "/async-invoke — model id + JSON input"},
}

const (
	aiFieldSystem = iota
	aiFieldPrompt
	aiFieldParams
	aiFieldCount
)

// ---- messages ------------------------------------------------------------

type aiDeltaMsg struct{ text string }

type aiFinishedMsg struct {
	text  string
	usage string
	err   error
}

// ---- update --------------------------------------------------------------

func (m Model) updateAI(k tea.KeyMsg, cmds []tea.Cmd) (Model, []tea.Cmd) {
	if m.inferenceClient == nil {
		if k.String() == "esc" {
			m.st = stateDroplets
		}
		return m, cmds
	}
	if m.aiPending {
		// Even mid-reply, esc must get the user out rather than trapping them.
		if k.String() == "esc" {
			m = m.blurAI()
			m.st = stateDroplets
		}
		return m, cmds
	}

	if m.aiPromptIn.Focused() || m.aiSystemIn.Focused() || m.aiParamsIn.Focused() {
		return m.updateAIFocused(k, cmds)
	}
	return m.updateAIUnfocused(k, cmds)
}

func (m Model) updateAIFocused(k tea.KeyMsg, cmds []tea.Cmd) (Model, []tea.Cmd) {
	switch k.String() {
	case "esc":
		m = m.blurAI()
		m.status = "AI inputs unfocused — tab re-focuses, esc again leaves, ? for keys"
		return m, cmds
	case "tab":
		m.aiFocusField = (m.aiFocusField + 1) % aiFieldCount
		return m.focusAIField(), cmds
	case "shift+tab":
		m.aiFocusField = (m.aiFocusField + aiFieldCount - 1) % aiFieldCount
		return m.focusAIField(), cmds
	case "ctrl+c":
		return m, append(cmds, tea.Quit)
	case "enter", "ctrl+j":
		if m.aiFocusField != aiFieldPrompt {
			break
		}
		return m.sendAI(cmds)
	}

	var cmd tea.Cmd
	switch m.aiFocusField {
	case aiFieldSystem:
		m.aiSystemIn, cmd = m.aiSystemIn.Update(k)
	case aiFieldPrompt:
		m.aiPromptIn, cmd = m.aiPromptIn.Update(k)
	case aiFieldParams:
		m.aiParamsIn, cmd = m.aiParamsIn.Update(k)
	}
	return m, append(cmds, cmd)
}

func (m Model) updateAIUnfocused(k tea.KeyMsg, cmds []tea.Cmd) (Model, []tea.Cmd) {
	switch k.String() {
	case "esc":
		m.st = stateDroplets
		m.status = "Droplets"
	case "tab", "i":
		return m.focusAIField(), cmds
	case "r":
		cmds = append(cmds, m.loadAIModelsCmd())
	case "[":
		if len(m.aiModels) > 0 {
			m.aiModelIdx = (m.aiModelIdx + len(m.aiModels) - 1) % len(m.aiModels)
			m.status = "Model: " + m.aiModels[m.aiModelIdx].ID
		}
	case "]":
		if len(m.aiModels) > 0 {
			m.aiModelIdx = (m.aiModelIdx + 1) % len(m.aiModels)
			m.status = "Model: " + m.aiModels[m.aiModelIdx].ID
		}
	case "left", "h":
		m.aiSurfaceIdx = (m.aiSurfaceIdx + len(aiSurfaces) - 1) % len(aiSurfaces)
		m.status = "Surface: " + aiSurfaces[m.aiSurfaceIdx].name
	case "right", "L":
		m.aiSurfaceIdx = (m.aiSurfaceIdx + 1) % len(aiSurfaces)
		m.status = "Surface: " + aiSurfaces[m.aiSurfaceIdx].name
	case "S":
		m.aiStreaming = !m.aiStreaming
		m.status = "Streaming " + onOff(m.aiStreaming)
	case "C":
		m.aiMessages = nil
		m.aiResponse = ""
		m.aiUsageInfo = ""
		m.status = "Conversation cleared"
	case "enter":
		return m.sendAI(cmds)
	}
	return m, cmds
}

func (m Model) focusAIField() Model {
	m.aiSystemIn.Blur()
	m.aiPromptIn.Blur()
	m.aiParamsIn.Blur()
	switch m.aiFocusField {
	case aiFieldSystem:
		m.aiSystemIn.Focus()
	case aiFieldPrompt:
		m.aiPromptIn.Focus()
	case aiFieldParams:
		m.aiParamsIn.Focus()
	}
	return m
}

func (m Model) blurAI() Model {
	m.aiSystemIn.Blur()
	m.aiPromptIn.Blur()
	m.aiParamsIn.Blur()
	return m
}

func (m Model) sendAI(cmds []tea.Cmd) (Model, []tea.Cmd) {
	prompt := strings.TrimSpace(m.aiPromptIn.Value())
	if prompt == "" {
		m.errText = "prompt is required"
		return m, cmds
	}
	params, err := parseAIParams(m.aiParamsIn.Value())
	if err != nil {
		m.errText = err.Error()
		return m, cmds
	}
	surface := aiSurfaces[m.aiSurfaceIdx]

	m.aiPending = true
	m.errText = ""
	m.aiResponse = ""
	m.aiUsageInfo = ""
	m.aiPromptIn.SetValue("")
	m.status = fmt.Sprintf("%s → %s", surface.name, m.aiModelID())
	// The conversational surfaces carry history; the one-shot ones do not.
	if surface.streams {
		m.aiMessages = append(m.aiMessages, inference.ChatMessage{Role: "user", Content: prompt})
	}

	streaming := m.aiStreaming && surface.streams
	if streaming {
		// Deltas arrive on a channel the UI drains one message at a time; the
		// buffer keeps a fast model from blocking on a slow render.
		ch := make(chan aiDeltaMsg, 256)
		done := make(chan aiFinishedMsg, 1)
		m.aiDeltas = ch
		m.aiDone = done
		cmds = append(cmds, m.runAIStreamCmd(prompt, params, surface, ch, done), waitAIDeltaCmd(ch, done))
		return m, cmds
	}
	m.aiDeltas = nil
	m.aiDone = nil
	return m, append(cmds, m.runAICmd(prompt, params, surface))
}

func (m Model) aiModelID() string {
	if len(m.aiModels) == 0 || m.aiModelIdx >= len(m.aiModels) {
		return ""
	}
	return m.aiModels[m.aiModelIdx].ID
}

// ---- commands ------------------------------------------------------------

func (m Model) loadAIModelsCmd() tea.Cmd {
	if m.inferenceClient == nil {
		return nil
	}
	m.busy = true
	client := m.inferenceClient
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		models, err := client.ListModels(ctx)
		if err != nil {
			return apiErrMsg{err: err}
		}
		return aiModelsLoadedMsg{models: models}
	}
}

// runAICmd covers the blocking surfaces and the conversational ones with
// streaming off.
func (m Model) runAICmd(prompt string, params aiParams, surface aiSurface) tea.Cmd {
	client := m.inferenceClient
	req := m.buildAIRequest(prompt, params, surface)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		text, usage, err := runAISurface(ctx, client, req, nil)
		return aiFinishedMsg{text: text, usage: usage, err: err}
	}
}

func (m Model) runAIStreamCmd(prompt string, params aiParams, surface aiSurface, ch chan aiDeltaMsg, done chan aiFinishedMsg) tea.Cmd {
	client := m.inferenceClient
	req := m.buildAIRequest(prompt, params, surface)
	return func() tea.Msg {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			text, usage, err := runAISurface(ctx, client, req, func(delta string) {
				ch <- aiDeltaMsg{text: delta}
			})
			done <- aiFinishedMsg{text: text, usage: usage, err: err}
		}()
		return nil
	}
}

// waitAIDeltaCmd blocks on whichever of the two channels speaks first, so the
// UI paints each token as it lands and finishes on the completion event. The
// finish message carries the whole assembled reply, so deltas still queued
// when it wins the select are not lost — they are simply superseded.
func waitAIDeltaCmd(ch chan aiDeltaMsg, done chan aiFinishedMsg) tea.Cmd {
	return func() tea.Msg {
		select {
		case d := <-ch:
			return d
		case f := <-done:
			return f
		}
	}
}

// aiRequest is one built call, independent of the Model so it can cross into a
// goroutine.
type aiRequest struct {
	surface  aiSurface
	model    string
	system   string
	prompt   string
	messages []inference.ChatMessage
	params   aiParams
	agentURL string
	agentKey string
	stream   bool
}

func (m Model) buildAIRequest(prompt string, params aiParams, surface aiSurface) aiRequest {
	return aiRequest{
		surface:  surface,
		model:    m.aiModelID(),
		system:   strings.TrimSpace(m.aiSystemIn.Value()),
		prompt:   prompt,
		messages: append([]inference.ChatMessage{}, m.aiMessages...),
		params:   params,
		agentURL: m.opts.AgentURL,
		agentKey: m.opts.AgentKey,
		stream:   m.aiStreaming && surface.streams,
	}
}

func runAISurface(ctx context.Context, client *inference.Client, r aiRequest, onDelta func(string)) (string, string, error) {
	switch r.surface.name {
	case "chat", "agent":
		o := inference.ChatOptions{
			Model:        r.model,
			Messages:     r.messages,
			SystemPrompt: r.system,
			AgentURL:     r.agentURL,
			AgentKey:     r.agentKey,
		}
		r.params.applyChat(&o)
		var (
			res *inference.Result
			err error
		)
		switch {
		case r.surface.name == "agent" && onDelta != nil:
			res, err = client.AgentChatStream(ctx, o, onDelta)
		case r.surface.name == "agent":
			res, err = client.AgentChat(ctx, o)
		case onDelta != nil:
			res, err = client.ChatStream(ctx, o, onDelta)
		default:
			res, err = client.Chat(ctx, o)
		}
		return resultText(res, err)

	case "messages":
		o := inference.MessagesOptions{
			Model:    r.model,
			Messages: r.messages,
			System:   r.system,
		}
		r.params.applyMessages(&o)
		if onDelta != nil {
			return resultText(client.MessagesStream(ctx, o, onDelta))
		}
		return resultText(client.Messages(ctx, o))

	case "responses":
		o := inference.ResponsesOptions{
			Model:        r.model,
			Input:        r.prompt,
			Instructions: r.system,
		}
		r.params.applyResponses(&o)
		if onDelta != nil {
			return resultText(client.ResponsesStream(ctx, o, onDelta))
		}
		return resultText(client.Responses(ctx, o))

	case "embeddings":
		res, err := client.Embed(ctx, inference.EmbedOptions{
			Model:          r.model,
			Input:          strings.Split(r.prompt, "\n"),
			EncodingFormat: r.params.str("encoding_format"),
			User:           r.params.str("user"),
		})
		if err != nil {
			return "", "", err
		}
		var b strings.Builder
		fmt.Fprintf(&b, "model: %s\n", res.Model)
		for _, v := range res.Vectors {
			fmt.Fprintf(&b, "row %d: %d dimensions", v.Index, v.Dimensions)
			if len(v.Embedding) >= 4 {
				fmt.Fprintf(&b, "  [%.4f %.4f %.4f %.4f …]", v.Embedding[0], v.Embedding[1], v.Embedding[2], v.Embedding[3])
			}
			b.WriteString("\n")
		}
		return b.String(), res.Usage.Summary(), nil

	case "images":
		o := inference.ImageOptions{Model: r.model, Prompt: r.prompt}
		r.params.applyImages(&o)
		res, err := client.GenerateImages(ctx, o)
		if err != nil {
			return "", "", err
		}
		prefix := r.params.str("save")
		if prefix == "" {
			prefix = "do-image"
		}
		paths, err := client.SaveImages(ctx, res.Images, func(i int) string {
			return fmt.Sprintf("%s-%d.%s", prefix, i+1, res.Format)
		})
		if err != nil {
			return "", "", err
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%d image(s) generated\n", len(res.Images))
		for i, p := range paths {
			fmt.Fprintf(&b, "  %d: %s\n", i+1, p)
		}
		for _, img := range res.Images {
			if img.RevisedPrompt != "" {
				fmt.Fprintf(&b, "revised prompt: %s\n", img.RevisedPrompt)
			}
		}
		return b.String(), res.Usage.Summary(), nil

	case "async-invoke":
		var input map[string]any
		if raw := r.params.str("input"); raw != "" {
			if err := json.Unmarshal([]byte(raw), &input); err != nil {
				return "", "", fmt.Errorf("input must be JSON: %w", err)
			}
		} else {
			input = map[string]any{"prompt": r.prompt}
		}
		modelID := r.params.str("model_id")
		if modelID == "" {
			modelID = r.model
		}
		out, err := client.AsyncInvoke(ctx, inference.AsyncInvokeOptions{
			ModelID: modelID,
			Input:   input,
			Tags:    inference.ParseTagCSV(r.params.str("tags")),
		})
		if err != nil {
			return "", "", err
		}
		return kvLines(out), "", nil
	}
	return "", "", fmt.Errorf("unknown surface: %s", r.surface.name)
}

func resultText(res *inference.Result, err error) (string, string, error) {
	if err != nil {
		return "", "", err
	}
	text := res.Text
	for _, tc := range res.ToolCalls {
		text += fmt.Sprintf("\n\n[tool call] %s(%s)", tc.Name, tc.Arguments)
	}
	usage := res.Usage.Summary()
	if res.FinishReason != "" {
		usage = strings.TrimSpace(usage + "  finish: " + res.FinishReason)
	}
	if res.StopReason != "" {
		usage = strings.TrimSpace(usage + "  stop: " + res.StopReason)
	}
	if res.Retrieval != nil {
		text += "\n\n[retrieval] " + strings.TrimSpace(kvLines(res.Retrieval))
	}
	return text, usage, nil
}

// ---- view ----------------------------------------------------------------

func (m Model) viewAI() string {
	if m.inferenceClient == nil {
		return lipgloss.NewStyle().Bold(true).Render("AI Inference") + "\n\n" +
			"Not configured. Set inference.model_access_key in the config to enable this tab.\n\n" +
			m.footer()
	}

	surface := aiSurfaces[m.aiSurfaceIdx]
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Render("AI Playground") + "\n")
	b.WriteString(lipgloss.NewStyle().Faint(true).Render(
		fmt.Sprintf("surface: %s (%s) | model: %s | streaming: %s | turns: %d",
			surface.name, surface.help, orDash(m.aiModelID()), onOff(m.aiStreaming), len(m.aiMessages)/2)) + "\n\n")

	b.WriteString(m.aiSystemIn.View() + "\n")
	b.WriteString(m.aiPromptIn.View() + "\n")
	b.WriteString(m.aiParamsIn.View() + "\n\n")

	if m.aiResponse != "" {
		body := m.aiResponse
		// Keep the newest output visible rather than the oldest.
		if limit := m.height - 16; limit > 3 {
			if lines := strings.Split(body, "\n"); len(lines) > limit {
				body = strings.Join(lines[len(lines)-limit:], "\n")
			}
		}
		b.WriteString(body + "\n")
	}
	if m.aiUsageInfo != "" {
		b.WriteString(lipgloss.NewStyle().Faint(true).Render(m.aiUsageInfo) + "\n")
	}

	b.WriteString("\n" + lipgloss.NewStyle().Faint(true).Render(
		"Keys: enter send | tab move | esc unfocus, esc again leave | "+
			"←/→ surface | [ ] model | S streaming | C clear | r reload models") + "\n")
	return b.String() + m.footer()
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// ---- parameter line ------------------------------------------------------

// aiParams is the parsed `key=value` parameter line. A `@path` value is read
// from a file, which is how JSON blobs (tools, thinking, logit_bias) get in
// without a multi-line editor.
type aiParams map[string]string

func parseAIParams(line string) (aiParams, error) {
	out := aiParams{}
	for _, field := range splitParams(line) {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			return nil, fmt.Errorf("bad parameter %q — expected key=value", field)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if strings.HasPrefix(value, "@") {
			data, err := os.ReadFile(strings.TrimPrefix(value, "@"))
			if err != nil {
				return nil, fmt.Errorf("reading %s: %w", value, err)
			}
			value = string(data)
		}
		out[key] = value
	}
	return out, nil
}

// splitParams splits on whitespace but keeps quoted values whole, so
// `stop="END OF LINE"` survives.
func splitParams(line string) []string {
	var (
		fields  []string
		cur     strings.Builder
		inQuote bool
	)
	for _, r := range line {
		switch {
		case r == '"':
			inQuote = !inQuote
		case (r == ' ' || r == '\t') && !inQuote:
			if cur.Len() > 0 {
				fields = append(fields, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		fields = append(fields, cur.String())
	}
	return fields
}

func (p aiParams) str(key string) string { return p[key] }

func (p aiParams) num(key string) *float64 {
	v, ok := p[key]
	if !ok {
		return nil
	}
	return inference.ParseFloat(v)
}

func (p aiParams) int(key string) *int {
	v, ok := p[key]
	if !ok {
		return nil
	}
	return inference.ParseInt(v)
}

func (p aiParams) bool(key string) *bool {
	v, ok := p[key]
	if !ok {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "y", "yes", "true", "on":
		return inference.Bool(true)
	default:
		return inference.Bool(false)
	}
}

func (p aiParams) list(key string) []string { return inference.SplitCSV(p[key]) }

// jsonAny decodes a parameter that carries JSON (tools, thinking, metadata).
func (p aiParams) jsonAny(key string) any {
	raw, ok := p[key]
	if !ok || strings.TrimSpace(raw) == "" {
		return nil
	}
	var v any
	if json.Unmarshal([]byte(raw), &v) != nil {
		// A bare string is a legitimate value for tool_choice.
		return raw
	}
	return v
}

func (p aiParams) jsonObject(key string) map[string]any {
	v, _ := p.jsonAny(key).(map[string]any)
	return v
}

func (p aiParams) jsonList(key string) []any {
	v, _ := p.jsonAny(key).([]any)
	return v
}

func (p aiParams) applyChat(o *inference.ChatOptions) {
	o.FrequencyPenalty = p.num("frequency_penalty")
	o.LogitBias = p.jsonObject("logit_bias")
	o.Logprobs = p.bool("logprobs")
	o.MaxCompletionTokens = p.int("max_completion_tokens")
	o.MaxTokens = p.int("max_tokens")
	o.Metadata = p.jsonObject("metadata")
	o.N = p.int("n")
	o.PresencePenalty = p.num("presence_penalty")
	o.ReasoningEffort = p.str("reasoning_effort")
	o.Seed = p.int("seed")
	o.Stop = p.list("stop")
	o.Temperature = p.num("temperature")
	o.ToolChoice = p.jsonAny("tool_choice")
	o.Tools = p.jsonList("tools")
	o.TopLogprobs = p.int("top_logprobs")
	o.TopP = p.num("top_p")
	o.User = p.str("user")
	o.IncludeUsage = p.bool("include_usage")
	o.K = p.int("k")
	o.RetrievalMethod = p.str("retrieval_method")
	o.IncludeRetrievalInfo = p.bool("include_retrieval_info")
	if model := p.str("model"); model != "" {
		o.Model = model
	}
}

func (p aiParams) applyMessages(o *inference.MessagesOptions) {
	o.MaxTokens = p.int("max_tokens")
	o.UserID = p.str("user_id")
	o.Metadata = p.jsonObject("metadata")
	o.ReasoningEffort = p.str("reasoning_effort")
	o.Speed = p.str("speed")
	o.StopSequences = p.list("stop_sequences")
	o.Temperature = p.num("temperature")
	o.Thinking = p.jsonObject("thinking")
	o.ToolChoice = p.jsonAny("tool_choice")
	o.Tools = p.jsonList("tools")
	o.TopK = p.int("top_k")
	o.TopP = p.num("top_p")
	if model := p.str("model"); model != "" {
		o.Model = model
	}
}

func (p aiParams) applyResponses(o *inference.ResponsesOptions) {
	o.MaxOutputTokens = p.int("max_output_tokens")
	o.Metadata = p.jsonObject("metadata")
	o.Stop = p.list("stop")
	o.Temperature = p.num("temperature")
	o.ToolChoice = p.jsonAny("tool_choice")
	o.Tools = p.jsonList("tools")
	o.TopP = p.num("top_p")
	o.User = p.str("user")
	o.IncludeUsage = p.bool("include_usage")
	if model := p.str("model"); model != "" {
		o.Model = model
	}
	if input := p.jsonAny("input"); input != nil {
		o.Input = input
	}
}

func (p aiParams) applyImages(o *inference.ImageOptions) {
	o.N = p.int("n")
	o.Background = p.str("background")
	o.Moderation = p.str("moderation")
	o.OutputCompression = p.int("output_compression")
	o.OutputFormat = p.str("output_format")
	o.PartialImages = p.int("partial_images")
	o.Quality = p.str("quality")
	o.Size = p.str("size")
	o.User = p.str("user")
	if model := p.str("model"); model != "" {
		o.Model = model
	}
}
