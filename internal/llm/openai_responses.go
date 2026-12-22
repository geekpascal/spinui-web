package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
)

// usesOpenAIResponses reports whether this client should talk to OpenAI's
// native Responses API (/v1/responses) instead of Chat Completions.
//
// Some models (GPT-6.1 and later, GPT-6 Astra, Codex, o3/o4) need it for tool
// calling at all. The rest of GPT-5 and GPT-6 do take tools on Chat
// Completions, but only with reasoning_effort "none", so an agent there never
// thinks between steps; they use Responses too, where tools and reasoning
// work together. That second group stays on Chat Completions when
// OPENAI_BASE_URL points somewhere else, since a compatible server may not
// have /responses. OPENAI_USE_RESPONSES_API=1 or 0 decides it for every model.
func (c *Client) usesOpenAIResponses() bool {
	if c.cfg.Provider != "openai" {
		return false
	}
	switch strings.TrimSpace(strings.ToLower(os.Getenv("OPENAI_USE_RESPONSES_API"))) {
	case "1", "true":
		return true
	case "0", "false":
		return false
	}
	return isOpenAIResponsesModel(c.cfg.Model) ||
		(isOpenAIReasoningModel(c.cfg.Model) && isOpenAIHost(c.cfg.BaseURL))
}

// isOpenAIResponsesModel reports whether a model only takes tools on the
// Responses API.
func isOpenAIResponsesModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	return gpt6Release(m) >= 1 ||
		strings.HasPrefix(m, "gpt-6-astra") ||
		strings.Contains(m, "codex") ||
		strings.HasPrefix(m, "o3") ||
		strings.HasPrefix(m, "o4-")
}

// gpt6Release returns N for a GPT-6.N model, such as 2 for gpt-6.2-sol, and 0
// for any other.
func gpt6Release(model string) int {
	rest, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(model)), "gpt-6.")
	if !ok {
		return 0
	}
	digits, _, _ := strings.Cut(rest, "-")
	n, _ := strconv.Atoi(digits)
	return n
}

// isOpenAIHost reports whether a base URL is OpenAI's own API, its regional
// hosts included. An empty one means the default, which is.
func isOpenAIHost(baseURL string) bool {
	if strings.TrimSpace(baseURL) == "" {
		return true
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "api.openai.com" || strings.HasSuffix(host, ".api.openai.com")
}

// openAIOutputTokens leaves room for reasoning, which counts toward
// max_output_tokens: a limit sized for the answer alone can be used up before
// any of the answer is written.
func openAIOutputTokens(model string, requested int, stream bool) int {
	if !openAIAcceptsReasoning(model) {
		return requested
	}
	return roomForReasoning(requested, stream)
}

type openAIResponsesRequest struct {
	Model           string                    `json:"model"`
	Instructions    string                    `json:"instructions,omitempty"`
	Input           []any                     `json:"input"`
	Tools           []openAIResponsesTool     `json:"tools,omitempty"`
	MaxOutputTokens int                       `json:"max_output_tokens,omitempty"`
	Stream          bool                      `json:"stream,omitempty"`
	Reasoning       *openAIResponsesReasoning `json:"reasoning,omitempty"`
	// Include asks for each reasoning item's encrypted content, which goes
	// back in the next request so the model keeps its reasoning between
	// steps without responses being stored. OpenAI sends it by default when
	// store is false; asking keeps servers that follow the older docs too.
	Include []string `json:"include,omitempty"`
	// Store is always false: every request carries the full history, so
	// nothing needs to stay on OpenAI's servers (Responses stores by default).
	Store bool `json:"store"`
}

// openAIResponsesReasoning carries only the effort. Reasoning summaries are
// not requested: OpenAI rejects them for organizations it has not verified.
type openAIResponsesReasoning struct {
	Effort string `json:"effort,omitempty"`
}

type openAIResponsesTool struct {
	Type        string         `json:"type"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
	// Strict is always false, as in Chat Completions. Left out, Responses
	// tries strict mode, which treats every optional parameter as required.
	Strict bool `json:"strict"`
}

type openAIResponsesUsage struct {
	InputTokens        int `json:"input_tokens"`
	OutputTokens       int `json:"output_tokens"`
	TotalTokens        int `json:"total_tokens"`
	InputTokensDetails *struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"input_tokens_details,omitempty"`
}

type openAIResponsesOutputItem struct {
	ID        string `json:"id,omitempty"`
	Type      string `json:"type"`
	Role      string `json:"role,omitempty"`
	CallID    string `json:"call_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
	Content   []struct {
		Type string `json:"type"`
		Text string `json:"text,omitempty"`
	} `json:"content,omitempty"`
	Summary []struct {
		Type string `json:"type"`
		Text string `json:"text,omitempty"`
	} `json:"summary,omitempty"`
}

type openAIResponsesPayload struct {
	ID                string                      `json:"id,omitempty"`
	Status            string                      `json:"status,omitempty"`
	Output            []openAIResponsesOutputItem `json:"output,omitempty"`
	Usage             *openAIResponsesUsage       `json:"usage,omitempty"`
	IncompleteDetails *struct {
		Reason string `json:"reason"`
	} `json:"incomplete_details,omitempty"`
	Error *struct {
		Message string `json:"message"`
		Code    string `json:"code,omitempty"`
	} `json:"error,omitempty"`
}

type openAIResponsesStreamEvent struct {
	Type        string                     `json:"type"`
	Delta       string                     `json:"delta,omitempty"`
	Arguments   string                     `json:"arguments,omitempty"`
	ItemID      string                     `json:"item_id,omitempty"`
	OutputIndex int                        `json:"output_index,omitempty"`
	Item        *openAIResponsesOutputItem `json:"item,omitempty"`
	Response    *openAIResponsesPayload    `json:"response,omitempty"`
	// An "error" event carries code and message at the top level.
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
	// Error is the older nested form of the same fields.
	Error *struct {
		Type    string `json:"type,omitempty"`
		Code    string `json:"code,omitempty"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (c *Client) buildOpenAIResponsesRequest(messages []Message, tools []ToolDefinition, stream bool, maxTokens int, quick bool) ([]byte, error) {
	if maxTokens <= 0 {
		maxTokens = c.maxOutputTokens()
	}
	maxTokens = openAIOutputTokens(c.cfg.Model, maxTokens, stream)
	budget := c.historyBudget(messages, tools, maxTokens)
	trimmed := TrimMessagesForBudget(messages, budget)

	var instructions []string
	var input []any
	for _, msg := range trimmed {
		switch msg.Role {
		case "system":
			txt := strings.TrimSpace(MessageString(msg))
			switch {
			case txt == "":
			case gpt6Release(c.cfg.Model) >= 2:
				// From GPT-6.2 on, OpenAI puts instructions after the input,
				// where they are never cached and cost full price on every
				// step. A developer message stays where it is and is cached.
				input = append(input, map[string]any{
					"type":    "message",
					"role":    "developer",
					"content": []map[string]any{{"type": "input_text", "text": txt}},
				})
			default:
				instructions = append(instructions, txt)
			}
		case "user":
			parts := openAIResponsesUserContent(msg.Content)
			if len(parts) > 0 {
				input = append(input, map[string]any{
					"type":    "message",
					"role":    "user",
					"content": parts,
				})
			}
		case "assistant":
			// The reply as OpenAI sent it, reasoning first, so the model
			// picks up its reasoning where it left off.
			if items := savedOpenAIItems(msg, c.cfg.Model); items != nil {
				for _, it := range items {
					input = append(input, it)
				}
				continue
			}
			if txt := MessageString(msg); txt != "" {
				input = append(input, map[string]any{
					"type": "message",
					"role": "assistant",
					"content": []map[string]any{
						{"type": "output_text", "text": txt},
					},
				})
			}
			for _, tc := range msg.ToolCalls {
				args := tc.Function.Arguments
				if strings.TrimSpace(args) == "" {
					args = "{}"
				}
				input = append(input, map[string]any{
					"type":      "function_call",
					"call_id":   tc.ID,
					"name":      tc.Function.Name,
					"arguments": args,
				})
			}
		case "tool":
			out := MessageString(msg)
			if out == "" {
				out = "(no output)"
			}
			input = append(input, map[string]any{
				"type":    "function_call_output",
				"call_id": msg.ToolCallID,
				"output":  out,
			})
		}
	}

	req := openAIResponsesRequest{
		Model:           c.cfg.Model,
		Instructions:    strings.Join(instructions, "\n\n"),
		Input:           input,
		MaxOutputTokens: maxTokens,
		Stream:          stream,
	}

	for _, t := range tools {
		params := t.Function.Parameters
		if params == nil {
			params = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		req.Tools = append(req.Tools, openAIResponsesTool{
			Type:        "function",
			Name:        t.Function.Name,
			Description: t.Function.Description,
			Parameters:  params,
		})
	}

	if effort := openAIReasoningEffort(c.cfg.Model, quick); effort != "" {
		req.Reasoning = &openAIResponsesReasoning{Effort: effort}
		if !quick {
			req.Include = []string{"reasoning.encrypted_content"}
		}
	}

	return json.Marshal(req)
}

// openAIReasoningEffort picks the reasoning effort for a Responses request,
// or "" for a model that does not take the reasoning field. Quick side tasks
// (titles, commit messages) run at low effort. Other requests use
// SPINUI_OPENAI_EFFORT when it is set, else medium: every OpenAI reasoning
// model accepts it, and it keeps thinking on for models whose own default is
// "none".
//
// The per-session reasoning setting is not used: the IDE always sends one
// (default "low", meant for Kimi) and hides its picker for OpenAI, so it
// would quietly downgrade GPT-6.x, as claudeEffort explains for Claude.
func openAIReasoningEffort(model string, quick bool) string {
	if !openAIAcceptsReasoning(model) {
		return ""
	}
	if quick {
		return "low"
	}
	switch effort := normalizeOpenAIReasoningEffort(os.Getenv("SPINUI_OPENAI_EFFORT")); {
	case effort == "":
		return "medium"
	case gpt6Release(model) >= 2 && (effort == "none" || effort == "minimal"):
		return "low" // these always think and reject "none"; OpenAI says to use low
	default:
		return effort
	}
}

// openAIAcceptsReasoning reports whether an OpenAI model takes the reasoning
// field: the o-series, Codex, and GPT-5/GPT-6 apart from their -chat
// variants. Others, such as GPT-4o opted in with OPENAI_USE_RESPONSES_API,
// reject it with a 400.
func openAIAcceptsReasoning(model string) bool {
	m := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "ft:")
	if strings.Contains(m, "-chat") {
		return false
	}
	if len(m) >= 2 && m[0] == 'o' && m[1] >= '1' && m[1] <= '9' {
		return true
	}
	return isOpenAIReasoningModel(m) || strings.Contains(m, "codex")
}

func normalizeOpenAIReasoningEffort(effort string) string {
	switch v := strings.ToLower(strings.TrimSpace(effort)); v {
	case "none", "minimal", "low", "medium", "high", "xhigh":
		return v
	case "max":
		return "high"
	default:
		return ""
	}
}

// openAIResponsesError reports an error the Responses API sent inside a
// successful HTTP response: a stream "error" event, a failed response, or an
// error body. Rate limits and server faults are labelled with the HTTP status
// they stand for, so retry and failover treat them like an HTTP 429 or 5xx.
func openAIResponsesError(code, message string) error {
	if message == "" {
		message = "request failed"
	}
	c := strings.ToLower(code)
	switch {
	case strings.Contains(c, "rate_limit") || strings.Contains(c, "too_many_requests"):
		return fmt.Errorf("openai responses API error 429 (%s): %s", code, message)
	case strings.Contains(c, "overloaded") || strings.Contains(c, "unavailable"):
		return fmt.Errorf("openai responses API error 503 (%s): %s", code, message)
	case strings.Contains(c, "server_error") || strings.Contains(c, "internal_error"):
		return fmt.Errorf("openai responses API error 500 (%s): %s", code, message)
	case code != "":
		return fmt.Errorf("openai responses API error (%s): %s", code, message)
	}
	return fmt.Errorf("openai responses API error: %s", message)
}

func openAIResponsesUserContent(content any) []map[string]any {
	switch v := content.(type) {
	case string:
		if v == "" {
			return nil
		}
		return []map[string]any{{"type": "input_text", "text": v}}
	case []ContentPart:
		out := make([]map[string]any, 0, len(v))
		for _, p := range v {
			switch p.Type {
			case "text":
				if p.Text != "" {
					out = append(out, map[string]any{"type": "input_text", "text": p.Text})
				}
			case "image_url":
				if p.ImageURL != nil && p.ImageURL.URL != "" {
					part := map[string]any{
						"type":      "input_image",
						"image_url": p.ImageURL.URL,
					}
					if p.ImageURL.Detail != "" {
						part["detail"] = p.ImageURL.Detail
					}
					out = append(out, part)
				}
			}
		}
		return out
	default:
		return nil
	}
}

func (c *Client) newOpenAIResponsesRequest(ctx context.Context, body []byte) (*http.Request, error) {
	base := strings.TrimRight(c.cfg.BaseURL, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/responses", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey())
	return req, nil
}

func (c *Client) openaiResponsesChatOnce(ctx context.Context, messages []Message, tools []ToolDefinition) (Message, error) {
	return c.openaiResponsesChatOnceWith(ctx, messages, tools, c.maxOutputTokens(), false)
}

func (c *Client) openaiResponsesQuickCompleteOnce(ctx context.Context, system, user string, maxTokens int) (string, error) {
	msg, err := c.openaiResponsesChatOnceWith(ctx, []Message{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}, nil, maxTokens, true)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(MessageString(msg)), nil
}

func (c *Client) openaiResponsesChatOnceWith(ctx context.Context, messages []Message, tools []ToolDefinition, maxTokens int, quick bool) (Message, error) {
	body, err := c.buildOpenAIResponsesRequest(messages, tools, false, maxTokens, quick)
	if err != nil {
		return Message{}, err
	}
	req, err := c.newOpenAIResponsesRequest(ctx, body)
	if err != nil {
		return Message{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return Message{}, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return Message{}, err
	}
	if resp.StatusCode >= 400 {
		return Message{}, withRetryAfter(resp, fmt.Errorf("openai responses API error %d: %s", resp.StatusCode, string(raw)))
	}
	var parsed openAIResponsesPayload
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Message{}, err
	}
	if parsed.Error != nil && (parsed.Error.Message != "" || parsed.Error.Code != "") {
		return Message{}, openAIResponsesError(parsed.Error.Code, parsed.Error.Message)
	}
	msg := messageFromOpenAIResponses(parsed, messages)
	var output struct {
		Output []json.RawMessage `json:"output"`
	}
	if json.Unmarshal(raw, &output) == nil {
		keepOpenAIItems(&msg, output.Output, c.cfg.Model)
	}
	return msg, nil
}

func messageFromOpenAIResponses(payload openAIResponsesPayload, prompt []Message) Message {
	msg := Message{Role: "assistant"}
	var text strings.Builder
	var reasoning strings.Builder

	for _, item := range payload.Output {
		switch item.Type {
		case "message":
			for _, part := range item.Content {
				if part.Type == "output_text" || part.Type == "text" {
					text.WriteString(part.Text)
				}
			}
		case "reasoning":
			for _, s := range item.Summary {
				if s.Text != "" {
					if reasoning.Len() > 0 {
						reasoning.WriteString("\n")
					}
					reasoning.WriteString(s.Text)
				}
			}
		case "function_call":
			args := item.Arguments
			if strings.TrimSpace(args) == "" {
				args = "{}"
			}
			callID := item.CallID
			if callID == "" {
				callID = item.ID
			}
			msg.ToolCalls = append(msg.ToolCalls, ToolCall{
				Index: len(msg.ToolCalls),
				ID:    callID,
				Type:  "function",
				Function: FunctionCall{
					Name:      item.Name,
					Arguments: args,
				},
			})
		}
	}

	msg.Content = text.String()
	msg.ReasoningContent = reasoning.String()
	msg.FinishReason = finishReasonFromOpenAIResponses(payload, len(msg.ToolCalls) > 0)
	if u := usageFromOpenAIResponses(payload.Usage); u != nil {
		msg.Usage = u
	} else {
		msg.Usage = EstimateUsage(prompt, msg)
	}
	return msg
}

func (c *Client) openaiResponsesStreamChatOnce(ctx context.Context, messages []Message, tools []ToolDefinition, onChunk func(Message)) (Message, error) {
	body, err := c.buildOpenAIResponsesRequest(messages, tools, true, c.maxOutputTokens(), false)
	if err != nil {
		return Message{}, err
	}
	req, err := c.newOpenAIResponsesRequest(ctx, body)
	if err != nil {
		return Message{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return Message{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return Message{}, withRetryAfter(resp, fmt.Errorf("openai responses API error %d: %s", resp.StatusCode, string(raw)))
	}

	var text strings.Builder
	var reasoning strings.Builder

	type streamedCall struct {
		callID string
		name   string
		args   strings.Builder
	}
	var calls []*streamedCall
	callsByItemID := make(map[string]*streamedCall)
	callsByOutIdx := make(map[int]*streamedCall)

	// assemble builds the message streamed so far. It is returned with errors
	// too, as Chat Completions does, so a retry that keeps already-streamed
	// output keeps the real text rather than an empty message.
	assemble := func() Message {
		msg := Message{Role: "assistant", Content: text.String(), ReasoningContent: reasoning.String()}
		for i, sc := range calls {
			args := sc.args.String()
			if strings.TrimSpace(args) == "" {
				args = "{}"
			}
			msg.ToolCalls = append(msg.ToolCalls, ToolCall{
				Index: i,
				ID:    sc.callID,
				Type:  "function",
				Function: FunctionCall{
					Name:      sc.name,
					Arguments: args,
				},
			})
		}
		return msg
	}

	var finalPayload *openAIResponsesPayload
	// Each output item as it finished (response.output_item.done), by its
	// place in the output; the completed response's own output if none came.
	done := map[int]json.RawMessage{}
	var finalOutput []json.RawMessage

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 256*1024), 8*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}
		var ev openAIResponsesStreamEvent
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			continue
		}

		switch ev.Type {
		case "response.output_text.delta":
			if ev.Delta != "" {
				text.WriteString(ev.Delta)
				if onChunk != nil {
					onChunk(Message{Role: "assistant", Content: ev.Delta})
				}
			}
		case "response.reasoning_summary_text.delta":
			if ev.Delta != "" {
				reasoning.WriteString(ev.Delta)
				if onChunk != nil {
					onChunk(Message{Role: "assistant", ReasoningContent: ev.Delta})
				}
			}
		case "response.output_item.added":
			if ev.Item != nil && ev.Item.Type == "function_call" {
				callID := ev.Item.CallID
				if callID == "" {
					callID = ev.Item.ID
				}
				sc := &streamedCall{callID: callID, name: ev.Item.Name}
				if ev.Item.Arguments != "" {
					sc.args.WriteString(ev.Item.Arguments)
				}
				calls = append(calls, sc)
				if ev.Item.ID != "" {
					callsByItemID[ev.Item.ID] = sc
				}
				callsByOutIdx[ev.OutputIndex] = sc
			}
		case "response.function_call_arguments.delta":
			sc := callsByItemID[ev.ItemID]
			if sc == nil {
				sc = callsByOutIdx[ev.OutputIndex]
			}
			if sc != nil && ev.Delta != "" {
				sc.args.WriteString(ev.Delta)
			}
		case "response.function_call_arguments.done":
			sc := callsByItemID[ev.ItemID]
			if sc == nil {
				sc = callsByOutIdx[ev.OutputIndex]
			}
			if sc != nil && ev.Arguments != "" && sc.args.Len() == 0 {
				sc.args.WriteString(ev.Arguments)
			}
		case "response.output_item.done":
			var finished struct {
				Item json.RawMessage `json:"item"`
			}
			if json.Unmarshal([]byte(data), &finished) == nil && len(finished.Item) > 0 {
				done[ev.OutputIndex] = finished.Item
			}
			if ev.Item != nil && ev.Item.Type == "function_call" {
				sc := callsByItemID[ev.Item.ID]
				if sc == nil {
					sc = callsByOutIdx[ev.OutputIndex]
				}
				if sc != nil && ev.Item.Arguments != "" && sc.args.Len() == 0 {
					sc.args.WriteString(ev.Item.Arguments)
				}
			}
		case "response.completed", "response.incomplete":
			if ev.Response != nil {
				finalPayload = ev.Response
				var final struct {
					Response struct {
						Output []json.RawMessage `json:"output"`
					} `json:"response"`
				}
				if json.Unmarshal([]byte(data), &final) == nil {
					finalOutput = final.Response.Output
				}
			}
		case "response.failed":
			code, message := "", "response failed"
			if ev.Response != nil && ev.Response.Error != nil {
				code, message = ev.Response.Error.Code, ev.Response.Error.Message
			}
			return assemble(), openAIResponsesError(code, message)
		case "error":
			code, message := ev.Code, ev.Message
			if ev.Error != nil {
				if code == "" {
					code = ev.Error.Code
				}
				if code == "" {
					code = ev.Error.Type
				}
				if message == "" {
					message = ev.Error.Message
				}
			}
			return assemble(), openAIResponsesError(code, message)
		}
	}
	if err := scanner.Err(); err != nil {
		return assemble(), err
	}

	full := assemble()
	if finalPayload != nil {
		full.FinishReason = finishReasonFromOpenAIResponses(*finalPayload, len(full.ToolCalls) > 0)
		full.Usage = usageFromOpenAIResponses(finalPayload.Usage)
	} else if len(full.ToolCalls) > 0 {
		full.FinishReason = "tool_calls"
	} else {
		full.FinishReason = "stop"
	}
	if full.Usage == nil {
		full.Usage = EstimateUsage(messages, full)
	}
	if len(done) > 0 {
		order := make([]int, 0, len(done))
		for i := range done {
			order = append(order, i)
		}
		sort.Ints(order)
		finalOutput = finalOutput[:0:0]
		for _, i := range order {
			finalOutput = append(finalOutput, done[i])
		}
	}
	keepOpenAIItems(&full, finalOutput, c.cfg.Model)
	return full, nil
}

// openAIItem is the part of an output item that says which turn it belongs to.
type openAIItem struct {
	Type             string `json:"type"`
	ID               string `json:"id"`
	CallID           string `json:"call_id"`
	Name             string `json:"name"`
	Arguments        string `json:"arguments"`
	EncryptedContent string `json:"encrypted_content"`
	Content          []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

// keepOpenAIItems keeps a reply's output items on msg, to go back with the
// next request, when it has reasoning that can: a reasoning item with its
// encrypted content. One without it can't go back, since nothing is stored
// on OpenAI's side to look it up by. A reply with no such reasoning keeps
// nothing, and goes back rebuilt from its text and tool calls as before.
func keepOpenAIItems(msg *Message, output []json.RawMessage, model string) {
	var keep []json.RawMessage
	reasons := false
	for _, raw := range output {
		var it openAIItem
		if json.Unmarshal(raw, &it) != nil {
			return
		}
		if it.Type == "reasoning" {
			if it.EncryptedContent == "" {
				continue
			}
			reasons = true
		}
		keep = append(keep, raw)
	}
	if reasons {
		msg.openaiItems = keep
		msg.openaiModel = model
	}
}

// savedOpenAIItems returns the output items to send back for an assistant
// turn, or nil when it has none, came from another model (which can't read
// them), or was changed after the reply arrived: then it is rebuilt from its
// text and tool calls, without reasoning.
func savedOpenAIItems(m Message, model string) []json.RawMessage {
	if len(m.openaiItems) == 0 || m.openaiModel != model {
		return nil
	}
	var text strings.Builder
	var calls []openAIItem
	for _, raw := range m.openaiItems {
		var it openAIItem
		if json.Unmarshal(raw, &it) != nil {
			return nil
		}
		switch it.Type {
		case "message":
			for _, part := range it.Content {
				if part.Type == "output_text" || part.Type == "text" {
					text.WriteString(part.Text)
				}
			}
		case "function_call":
			calls = append(calls, it)
		}
	}
	if text.String() != MessageString(m) || len(calls) != len(m.ToolCalls) {
		return nil
	}
	for i, it := range calls {
		id, args := it.CallID, it.Arguments
		if id == "" {
			id = it.ID
		}
		if strings.TrimSpace(args) == "" {
			args = "{}"
		}
		tc := m.ToolCalls[i].Function
		if m.ToolCalls[i].ID != id || tc.Name != it.Name || tc.Arguments != args {
			return nil
		}
	}
	return m.openaiItems
}

// openAIReasoningChars is the size of the reasoning a turn sends back, for
// the history budget: the model reads it as input.
func openAIReasoningChars(m Message) int {
	n := 0
	for _, raw := range m.openaiItems {
		if strings.Contains(string(raw), `"encrypted_content"`) {
			n += len(raw)
		}
	}
	return n
}

func finishReasonFromOpenAIResponses(payload openAIResponsesPayload, hasTools bool) string {
	if payload.Status == "incomplete" && payload.IncompleteDetails != nil && payload.IncompleteDetails.Reason == "max_output_tokens" {
		return "length"
	}
	if hasTools {
		return "tool_calls"
	}
	return "stop"
}

func usageFromOpenAIResponses(u *openAIResponsesUsage) *Usage {
	if u == nil || (u.InputTokens == 0 && u.OutputTokens == 0 && u.TotalTokens == 0) {
		return nil
	}
	cached := 0
	if u.InputTokensDetails != nil {
		cached = u.InputTokensDetails.CachedTokens
	}
	total := u.TotalTokens
	if total == 0 {
		total = u.InputTokens + u.OutputTokens
	}
	return &Usage{
		PromptTokens:         u.InputTokens,
		CompletionTokens:     u.OutputTokens,
		TotalTokens:          total,
		CacheReadInputTokens: cached,
	}
}
