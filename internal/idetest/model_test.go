package idetest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"spinui/internal/agent"
)

// fakeModel is a stand-in for an OpenAI-compatible model server. Each test
// registers a script under a key and puts "[smoke:key]" in its chat message;
// the model then makes the script's tool calls one per request and ends
// with its reply. It keeps no state between requests: the step is the
// number of tool calls since the message that named the script.
type fakeModel struct {
	srv *httptest.Server

	mu      sync.Mutex
	scripts map[string]script
	seen    map[string]string   // the last user message that named each script
	images  map[string][]string // the image URLs that message came with
}

type script struct {
	steps    []step
	think    string        // thinking streamed before the reply, if any
	thinkFor time.Duration // how long the model stops after that thinking
	reply    string        // the closing message, once every step has run
	pause    time.Duration // how long the model thinks before the reply
	// hold, if set, keeps the reply back until the test closes it, for a
	// check that needs the run still going however slow the machine is.
	hold <-chan struct{}
	// fail, if set, answers every request with this HTTP status and an
	// OpenAI-style error, as a provider does for a model it doesn't have.
	fail int
	// suggest is the next message the model suggests once the script's turn
	// has finished (agent/suggest.go); with none it answers NONE.
	suggest string
}

type step struct {
	think string         // thinking streamed before anything else, if any
	text  string         // said before the tool call, if anything
	tool  string         // the tool to call
	args  map[string]any // its arguments
}

const fakeModelName = "smoke-model"

func newFakeModel() *fakeModel {
	m := &fakeModel{scripts: map[string]script{}, seen: map[string]string{}, images: map[string][]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"object":"list","data":[{"id":%q,"object":"model"}]}`, fakeModelName)
	})
	mux.HandleFunc("/v1/chat/completions", m.chat)
	m.srv = httptest.NewServer(mux)
	return m
}

// baseURL is what LOCAL_BASE_URL and the IDE's saved config point at.
func (m *fakeModel) baseURL() string { return m.srv.URL + "/v1" }

func (m *fakeModel) Close() { m.srv.Close() }

// script registers what the model does for a chat message containing
// "[smoke:key]".
func (m *fakeModel) script(key string, s script) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scripts[key] = s
}

// lastMessage is the text of the last user message that named key, as the
// model received it.
func (m *fakeModel) lastMessage(key string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.seen[key]
}

// lastImages is the image URLs (data: URLs, from the IDE) that the last
// user message naming key came with.
func (m *fakeModel) lastImages(key string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.images[key]
}

type chatMessage struct {
	Role      string            `json:"role"`
	Content   json.RawMessage   `json:"content"`
	ToolCalls []json.RawMessage `json:"tool_calls"`
}

// scriptKey is the key of the script a message names with "[smoke:key]".
func scriptKey(text string) string {
	at := strings.Index(text, "[smoke:")
	if at < 0 {
		return ""
	}
	end := strings.Index(text[at:], "]")
	if end < 0 {
		return ""
	}
	return text[at+len("[smoke:") : at+end]
}

// suggestRequest answers the request for a suggested next message, made
// once a turn has finished: the suggestion of the script the turn's message
// named, or NONE. It reports whether this was that request.
func (m *fakeModel) suggestRequest(w http.ResponseWriter, msgs []chatMessage) bool {
	first, _, _ := strings.Cut(agent.SuggestSystemPrompt, "\n")
	if len(msgs) != 2 || msgs[0].Role != "system" || !strings.HasPrefix(msgs[0].text(), first) {
		return false
	}
	reply := "NONE"
	m.mu.Lock()
	if s, ok := m.scripts[scriptKey(msgs[1].text())]; ok && s.suggest != "" {
		reply = s.suggest
	}
	m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"choices": []any{map[string]any{"index": 0, "finish_reason": "stop",
			"message": map[string]any{"role": "assistant", "content": reply}}},
		"usage": map[string]any{"prompt_tokens": 300, "completion_tokens": 12, "total_tokens": 312},
	})
	return true
}

// text is a message's content, whether sent as a string or as parts.
func (c chatMessage) text() string {
	var s string
	if json.Unmarshal(c.Content, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(c.Content, &parts)
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

// imageURLs is the URLs of a message's image parts.
func (c chatMessage) imageURLs() []string {
	var parts []struct {
		Type     string `json:"type"`
		ImageURL struct {
			URL string `json:"url"`
		} `json:"image_url"`
	}
	_ = json.Unmarshal(c.Content, &parts)
	var urls []string
	for _, p := range parts {
		if p.Type == "image_url" {
			urls = append(urls, p.ImageURL.URL)
		}
	}
	return urls
}

func (m *fakeModel) chat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Messages []chatMessage     `json:"messages"`
		Tools    []json.RawMessage `json:"tools"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if m.suggestRequest(w, req.Messages) {
		return
	}

	var chunks []map[string]any
	delta := func(d map[string]any) {
		chunks = append(chunks, map[string]any{"choices": []any{map[string]any{"index": 0, "delta": d}}})
	}
	say := func(text string) {
		for len(text) > 0 { // stream it in pieces, as a model would
			n := min(len(text), 24)
			delta(map[string]any{"content": text[:n]})
			text = text[n:]
		}
	}
	think := func(text string) { // reasoning_content, as DeepSeek and Kimi send it
		for len(text) > 0 {
			n := min(len(text), 24)
			delta(map[string]any{"reasoning_content": text[:n]})
			text = text[n:]
		}
	}
	finish := "stop"
	var pause time.Duration
	var hold <-chan struct{}
	// The model stops after the chunk at this index for thinkFor.
	thinkEnd, thinkFor := -1, time.Duration(0)

	if len(req.Tools) == 0 {
		say("Smoke test") // a title, a commit message, a summary
	} else {
		key, from := "", -1
		for i, msg := range req.Messages {
			if msg.Role != "user" {
				continue
			}
			t := msg.text()
			if at := strings.Index(t, "[smoke:"); at >= 0 {
				if end := strings.Index(t[at:], "]"); end > 0 {
					key, from = t[at+len("[smoke:"):at+end], i
				}
			}
		}
		m.mu.Lock()
		s, ok := m.scripts[key]
		if from >= 0 {
			m.seen[key] = req.Messages[from].text()
			m.images[key] = req.Messages[from].imageURLs()
		}
		m.mu.Unlock()
		done := 0
		if from >= 0 {
			for _, msg := range req.Messages[from+1:] {
				if msg.Role == "assistant" {
					done += len(msg.ToolCalls)
				}
			}
		}
		if ok && s.fail != 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(s.fail)
			fmt.Fprintf(w, `{"error":{"message":"The model %s does not exist","type":"invalid_request_error","code":"model_not_found"}}`, fakeModelName)
			return
		}
		switch {
		case !ok:
			say("There's no script for this message.")
		case done < len(s.steps):
			st := s.steps[done]
			think(st.think)
			if st.text != "" {
				say(st.text)
			}
			args, _ := json.Marshal(st.args)
			delta(map[string]any{"tool_calls": []any{map[string]any{
				"index": 0, "id": fmt.Sprintf("call_%s_%d", key, done), "type": "function",
				"function": map[string]any{"name": st.tool, "arguments": string(args)},
			}}})
			finish = "tool_calls"
		default:
			pause, hold = s.pause, s.hold
			think(s.think)
			thinkEnd, thinkFor = len(chunks)-1, s.thinkFor
			say(s.reply)
		}
	}
	chunks = append(chunks, map[string]any{
		"choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": finish}},
		"usage":   map[string]any{"prompt_tokens": 1200, "completion_tokens": 80, "total_tokens": 1280},
	})

	select {
	case <-time.After(pause):
	case <-r.Context().Done():
		return
	}
	if hold != nil {
		select {
		case <-hold:
		case <-r.Context().Done():
			return
		}
	}
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	for i, c := range chunks {
		b, _ := json.Marshal(c)
		fmt.Fprintf(w, "data: %s\n\n", b)
		if flusher != nil {
			flusher.Flush()
		}
		time.Sleep(5 * time.Millisecond)
		if i == thinkEnd && thinkFor > 0 {
			select {
			case <-time.After(thinkFor):
			case <-r.Context().Done():
				return
			}
		}
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}
