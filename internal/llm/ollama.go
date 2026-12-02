package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Ollama's own chat API. Its OpenAI-compatible /v1 endpoint always runs a
// model at the server's default context (4096 tokens on most installs) and
// ignores any request for more, so SpinUI's instructions and tools were cut
// to a fraction before the model saw them. /api/chat takes options.num_ctx,
// so local models served by Ollama go through it.

// localHTTP has no overall time limit; ollamaChatOnce ends a request only
// when the model goes quiet.
var localHTTP = &http.Client{Transport: func() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 0
	return t
}()}

const (
	localFirstOutputWait = 5 * time.Minute
	localQuietWait       = 2 * time.Minute
)

// defaultLocalContext is the context SpinUI asks Ollama for, unless the model
// is built for less or SPINUI_LOCAL_CONTEXT says otherwise. 32K holds the
// instructions, the tools and a working conversation.
const defaultLocalContext = 32768

var ollamaProbe = struct {
	sync.Mutex
	isOllama map[string]bool // server root → it is Ollama
	checked  map[string]time.Time
	models   map[string]ollamaModelFacts // root|model → what /api/show said
}{isOllama: map[string]bool{}, checked: map[string]time.Time{}, models: map[string]ollamaModelFacts{}}

// ollamaModelFacts is what SpinUI needs from /api/show.
type ollamaModelFacts struct {
	Context  int  // the context length the model was trained for; 0 if unknown
	Thinking bool // the model can think before it answers
}

// ollamaRootFor returns the server root (without /v1) when baseURL is an
// Ollama server, and "" otherwise. The answer is cached; a "no" is checked
// again after a minute in case Ollama was started late.
func ollamaRootFor(baseURL string) string {
	root := strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(baseURL), "/"), "/v1")
	if root == "" {
		return ""
	}
	ollamaProbe.Lock()
	known, seen := ollamaProbe.isOllama[root]
	at := ollamaProbe.checked[root]
	ollamaProbe.Unlock()
	if seen && (known || time.Since(at) < time.Minute) {
		if known {
			return root
		}
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	var v struct {
		Version string `json:"version"`
	}
	is := getJSON(ctx, &http.Client{Timeout: 1500 * time.Millisecond}, http.MethodGet, root+"/api/version", nil, &v) == nil && v.Version != ""
	ollamaProbe.Lock()
	ollamaProbe.isOllama[root], ollamaProbe.checked[root] = is, time.Now()
	ollamaProbe.Unlock()
	if is {
		return root
	}
	return ""
}

// usesOllamaNative reports whether this client talks to Ollama's /api/chat.
func (c *Client) usesOllamaNative() bool {
	return c.cfg.Provider == LocalProviderID && ollamaRootFor(c.cfg.BaseURL) != ""
}

// localContextTokens is the context SpinUI runs a local model with.
func localContextTokens(root, model string) int {
	if v := strings.TrimSpace(os.Getenv("SPINUI_LOCAL_CONTEXT")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 2048 {
			return n
		}
	}
	n := defaultLocalContext
	if own := ollamaModel(root, model).Context; own > 0 && own < n {
		n = own
	}
	return n
}

// ollamaModel asks Ollama about a model once: the context it was trained for
// (model_info's "<arch>.context_length") and whether it thinks.
func ollamaModel(root, model string) ollamaModelFacts {
	if root == "" || model == "" {
		return ollamaModelFacts{}
	}
	key := root + "|" + model
	ollamaProbe.Lock()
	facts, ok := ollamaProbe.models[key]
	ollamaProbe.Unlock()
	if ok {
		return facts
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var show struct {
		Capabilities []string       `json:"capabilities"`
		ModelInfo    map[string]any `json:"model_info"`
	}
	if err := getJSON(ctx, &http.Client{Timeout: 3 * time.Second}, http.MethodPost, root+"/api/show", map[string]string{"model": model}, &show); err != nil {
		return facts // not cached: ask again next time
	}
	for k, v := range show.ModelInfo {
		if strings.HasSuffix(k, ".context_length") {
			if f, ok := v.(float64); ok && f > 0 {
				facts.Context = int(f)
			}
		}
	}
	for _, c := range show.Capabilities {
		if c == "thinking" {
			facts.Thinking = true
		}
	}
	ollamaProbe.Lock()
	ollamaProbe.models[key] = facts
	ollamaProbe.Unlock()
	return facts
}

type ollamaChatRequest struct {
	Model    string           `json:"model"`
	Messages []ollamaMessage  `json:"messages"`
	Tools    []ToolDefinition `json:"tools,omitempty"`
	Stream   bool             `json:"stream"`
	Think    *bool            `json:"think,omitempty"`
	Options  map[string]any   `json:"options,omitempty"`
}

type ollamaMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content"`
	Thinking  string           `json:"thinking,omitempty"`
	Images    []string         `json:"images,omitempty"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
	ToolName  string           `json:"tool_name,omitempty"`
}

type ollamaToolCall struct {
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type ollamaChatChunk struct {
	Message         ollamaMessage `json:"message"`
	Done            bool          `json:"done"`
	DoneReason      string        `json:"done_reason"`
	PromptEvalCount int           `json:"prompt_eval_count"`
	EvalCount       int           `json:"eval_count"`
	Error           string        `json:"error"`
}

// ollamaOptions are the model options sent with every request. Every call to
// a model must ask for the same context: Ollama reloads the model whenever it
// changes, which on a laptop costs seconds each time.
func (c *Client) ollamaOptions(root string, maxTokens int) map[string]any {
	ctxTokens := localContextTokens(root, c.cfg.Model)
	if maxTokens <= 0 || maxTokens > ctxTokens/4 {
		maxTokens = ctxTokens / 4
	}
	opts := map[string]any{"num_ctx": ctxTokens, "num_predict": maxTokens}
	if t, ok := localTemperature(); ok {
		opts["temperature"] = t
	}
	return opts
}

// ollamaHistoryBudget is how many characters of conversation fit beside the
// tools and the reply: about 3 characters a token, the same rate the hosted
// providers are trimmed at.
func ollamaHistoryBudget(opts map[string]any, tools []ToolDefinition) int {
	ctxTokens, _ := opts["num_ctx"].(int)
	reply, _ := opts["num_predict"].(int)
	budget := (ctxTokens - reply) * 3
	if len(tools) > 0 {
		if raw, err := json.Marshal(tools); err == nil {
			budget -= len(raw)
		}
	}
	if budget < 6_000 {
		budget = 6_000
	}
	return budget
}

// localTemperature is the sampling temperature for local models. Small models
// call tools far more reliably when they sample less freely, so SpinUI asks
// for 0.2 unless SPINUI_LOCAL_TEMPERATURE says otherwise ("default" leaves
// the model's own setting).
func localTemperature() (float64, bool) {
	v := strings.TrimSpace(os.Getenv("SPINUI_LOCAL_TEMPERATURE"))
	if strings.EqualFold(v, "default") {
		return 0, false
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 {
		return f, true
	}
	return 0.2, true
}

// toOllamaMessages converts the conversation to Ollama's shape: plain string
// content, images as base64, tool arguments as objects, and each tool result
// named after the tool that produced it.
func (c *Client) toOllamaMessages(messages []Message, budget int) []ollamaMessage {
	msgs := c.normalizeMessagesForAPI(TrimMessagesForBudget(messages, budget))
	callNames := map[string]string{}
	out := make([]ollamaMessage, 0, len(msgs))
	for _, m := range msgs {
		om := ollamaMessage{Role: m.Role}
		switch v := m.Content.(type) {
		case string:
			om.Content = v
		case []ContentPart:
			var text []string
			for _, p := range v {
				switch {
				case p.Type == "text":
					text = append(text, p.Text)
				case p.ImageURL != nil:
					if i := strings.Index(p.ImageURL.URL, "base64,"); i >= 0 {
						om.Images = append(om.Images, p.ImageURL.URL[i+len("base64,"):])
					}
				}
			}
			om.Content = strings.Join(text, "\n")
		default:
			om.Content = MessageString(m)
		}
		if textCalls(m.ToolCalls) {
			// The model wrote these calls as text: show them back to it the
			// way it wrote them, not in the chat template's tool-call form
			// (which escapes every < in a file as \u003c, and which the
			// model then copies).
			om.Content = strings.TrimSpace(om.Content + "\n\n" + callsAsText(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				callNames[tc.ID] = tc.Function.Name
			}
			out = append(out, om)
			continue
		}
		for _, tc := range m.ToolCalls {
			var call ollamaToolCall
			call.Function.Name = tc.Function.Name
			args := strings.TrimSpace(tc.Function.Arguments)
			if args == "" || !json.Valid([]byte(args)) {
				args = "{}"
			}
			call.Function.Arguments = json.RawMessage(args)
			om.ToolCalls = append(om.ToolCalls, call)
			if tc.ID != "" {
				callNames[tc.ID] = tc.Function.Name
			}
		}
		if m.Role == "tool" {
			om.ToolName = m.Name
			if om.ToolName == "" {
				om.ToolName = callNames[m.ToolCallID]
			}
		}
		out = append(out, om)
	}
	return out
}

// ollamaChatOnce sends one request to /api/chat and streams the reply to
// onChunk (which may be nil).
func (c *Client) ollamaChatOnce(ctx context.Context, messages []Message, tools []ToolDefinition, maxTokens int, onChunk func(Message)) (Message, error) {
	root := ollamaRootFor(c.cfg.BaseURL)
	if root == "" {
		return Message{}, fmt.Errorf("local: %s is not an Ollama server", c.cfg.BaseURL)
	}
	opts := c.ollamaOptions(root, maxTokens)
	chat := ollamaChatRequest{
		Model:    c.cfg.Model,
		Messages: c.toOllamaMessages(messages, ollamaHistoryBudget(opts, tools)),
		Tools:    tools,
		Stream:   true,
		Options:  opts,
	}
	if ollamaModel(root, c.cfg.Model).Thinking {
		think := true
		chat.Think = &think
	}
	body, err := json.Marshal(chat)
	if err != nil {
		return Message{}, err
	}
	// A local model on a slow computer can take minutes to finish a long
	// file, so there is no cap on the whole reply. The request ends only if
	// the model goes quiet: no first word for 5 minutes (loading the model
	// and reading the prompt), or a 2-minute gap after that.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var quiet atomic.Bool
	idle := time.AfterFunc(localFirstOutputWait, func() { quiet.Store(true); cancel() })
	defer idle.Stop()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, root+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return Message{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key := strings.TrimSpace(os.Getenv("LOCAL_API_KEY")); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := localHTTP.Do(req)
	if err != nil {
		if quiet.Load() {
			return Message{}, fmt.Errorf("local model gave no output for %s (timeout)", localFirstOutputWait)
		}
		return Message{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error != "" {
			raw = []byte(e.Error)
		}
		return Message{}, withRetryAfter(resp, fmt.Errorf("local API error %d: %s", resp.StatusCode, strings.TrimSpace(string(raw))))
	}

	msg := Message{Role: "assistant"}
	var content strings.Builder
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 256*1024), 8*1024*1024)
	for scanner.Scan() {
		idle.Reset(localQuietWait)
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var chunk ollamaChatChunk
		if err := json.Unmarshal(line, &chunk); err != nil {
			continue
		}
		if chunk.Error != "" {
			msg.Content = content.String()
			return msg, fmt.Errorf("local API error: %s", chunk.Error)
		}
		delta := Message{Role: "assistant"}
		if t := chunk.Message.Thinking; t != "" {
			msg.ReasoningContent += t
			delta.ReasoningContent = t
		}
		if s := chunk.Message.Content; s != "" {
			content.WriteString(s)
			delta.Content = s
		}
		for _, tc := range chunk.Message.ToolCalls {
			call := ToolCall{
				Index:    len(msg.ToolCalls),
				ID:       newLocalCallID(),
				Type:     "function",
				Function: FunctionCall{Name: tc.Function.Name, Arguments: string(tc.Function.Arguments)},
			}
			if strings.TrimSpace(call.Function.Arguments) == "" || call.Function.Arguments == "null" {
				call.Function.Arguments = "{}"
			}
			msg.ToolCalls = append(msg.ToolCalls, call)
			delta.ToolCalls = append(delta.ToolCalls, call)
		}
		if onChunk != nil && (delta.Content != nil || delta.ReasoningContent != "" || len(delta.ToolCalls) > 0) {
			onChunk(delta)
		}
		if chunk.Done {
			switch {
			case chunk.DoneReason == "length":
				msg.FinishReason = "length"
			case len(msg.ToolCalls) > 0:
				msg.FinishReason = "tool_calls"
			default:
				msg.FinishReason = "stop"
			}
			if chunk.PromptEvalCount > 0 || chunk.EvalCount > 0 {
				msg.Usage = &Usage{
					PromptTokens:     chunk.PromptEvalCount,
					CompletionTokens: chunk.EvalCount,
					TotalTokens:      chunk.PromptEvalCount + chunk.EvalCount,
				}
			}
			break
		}
	}
	msg.Content = content.String()
	if err := scanner.Err(); err != nil {
		if quiet.Load() {
			return msg, fmt.Errorf("local model stopped responding for %s (timeout)", localQuietWait)
		}
		return msg, err
	}
	if msg.Usage == nil {
		msg.Usage = EstimateUsage(messages, msg)
	}
	return msg, nil
}

var localCallSeq struct {
	sync.Mutex
	n int
}

// newLocalCallID names a tool call the server gave no ID. Ollama never does,
// and the agent pairs each result with its call by ID.
func newLocalCallID() string {
	localCallSeq.Lock()
	defer localCallSeq.Unlock()
	localCallSeq.n++
	return fmt.Sprintf("call_local_%d_%d", time.Now().Unix()%100000, localCallSeq.n)
}

// textCalls reports whether every call in a reply was written as text.
func textCalls(calls []ToolCall) bool {
	if len(calls) == 0 {
		return false
	}
	for _, c := range calls {
		if !strings.HasPrefix(c.ID, textCallIDPrefix) {
			return false
		}
	}
	return true
}

// callsAsText writes calls the way small models write them: one JSON object
// per line in a json fence, with the path before the file's contents.
func callsAsText(calls []ToolCall) string {
	var b strings.Builder
	b.WriteString("```json\n")
	for _, c := range calls {
		name, _ := marshalArgs(c.Function.Name)
		b.WriteString(`{"name": ` + name + `, "arguments": ` + orderedArgs(c.Function.Arguments) + "}\n")
	}
	b.WriteString("```")
	return b.String()
}

// orderedArgs writes an arguments object with path first and long text
// (content, new_str) last, the order a person, and a model, reads best.
func orderedArgs(raw string) string {
	var args map[string]any
	if json.Unmarshal([]byte(raw), &args) != nil {
		return "{}"
	}
	rank := func(k string) int {
		switch k {
		case "path":
			return 0
		case "content", "new_str":
			return 2
		}
		return 1
	}
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if rank(keys[i]) != rank(keys[j]) {
			return rank(keys[i]) < rank(keys[j])
		}
		return keys[i] < keys[j]
	})
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		kj, _ := marshalArgs(k)
		vj, err := marshalArgs(args[k])
		if err != nil {
			continue
		}
		parts = append(parts, kj+": "+vj)
	}
	return "{" + strings.Join(parts, ", ") + "}"
}
