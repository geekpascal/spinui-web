package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"spinui/internal/agent"
	"spinui/internal/llm"
)

func callAgentAPI(t *testing.T, handler http.HandlerFunc, method, session, agentID, body string) (int, map[string]any) {
	t.Helper()
	q := url.Values{"session": {session}, "agent": {agentID}}
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(method, "/api/agent?"+q.Encode(), strings.NewReader(body)))
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("%s: %v — %s", method, err, rec.Body.String())
	}
	return rec.Code, payload
}

// sameJSON says whether two JSON texts hold the same value, whatever the
// order of their keys.
func sameJSON(a, b string) bool {
	var x, y any
	return json.Unmarshal([]byte(a), &x) == nil && json.Unmarshal([]byte(b), &y) == nil && reflect.DeepEqual(x, y)
}

func briefRound(b userBrief, more ...agent.Event) []agent.Event {
	e, ok := briefEvent(&b)
	if !ok {
		panic("brief too big")
	}
	return append([]agent.Event{e}, more...)
}

func attached(text string) string {
	return attachedContextStart + "\n--- File: site/index.html ---\n<h1>Site</h1>\n--- END ---\n" + attachedContextEnd + text
}

// Edit and resend cuts the chat at the message the window shows, and undoes
// the turns after it by their saved replies: two turns that never saved one
// (the server stopped mid-run) don't shift which turns' files are undone. The
// message comes back as the user wrote it, with what they attached, not with
// the attached file's contents the agent read.
func TestRevertCutsAtTheMessageTheWindowShows(t *testing.T) {
	openTestStore(t)
	session, id := "sess-revert", "agent-revert"
	files := []json.RawMessage{json.RawMessage(`{"type":"file","project":"site","path":"index.html","isDir":false}`)}
	msgs := []llm.Message{
		{Role: "user", Content: "first, never answered"},
		{Role: "user", Content: "second, never answered"},
		{Role: "user", Content: "make a"},
		{Role: "assistant", Content: "Made a."},
		{Role: "user", Content: attached("make b")},
		{Role: "assistant", Content: "Made b."},
	}
	rounds := [][]agent.Event{
		briefRound(userBrief{Text: "make a"}, agent.Event{Type: "notice", Content: "turn a"}),
		briefRound(userBrief{Text: "make b", Files: files}, agent.Event{Type: "notice", Content: "turn b"}),
	}
	if err := saveAgentToDisk(session, id, "", "Revert", msgs, rounds); err != nil {
		t.Fatal(err)
	}
	s := New("0")

	code, payload := callAgentAPI(t, s.handleAgentRevert, http.MethodPost, session, id, `{"turnIndex":4,"shown":6}`)
	if code != http.StatusOK {
		t.Fatalf("revert: %d %v", code, payload)
	}
	brief, _ := json.Marshal(payload["brief"])
	if want := `{"text":"make b","files":[{"type":"file","project":"site","path":"index.html","isDir":false}]}`; !sameJSON(string(brief), want) {
		t.Errorf("the message came back as %s, want %s", brief, want)
	}
	_, kept, keptRounds, err := loadAgentFromDisk(session, id)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(kept, msgs[:4]) {
		t.Errorf("kept messages %v, want the four before make b", kept)
	}
	if len(keptRounds) != 1 || keptRounds[0][1].Content != "turn a" {
		t.Errorf("kept rounds %v, want turn a's only", keptRounds)
	}
}

// A window that shows the chat differently from how it is saved (another
// window reverted it, or a turn it shows was never saved), or that asks to go
// back to anything but one of the user's messages, is told the chat changed,
// and nothing is cut.
func TestRevertRefusesAWindowThatMissedAChange(t *testing.T) {
	openTestStore(t)
	session, id := "sess-stale", "agent-stale"
	msgs := []llm.Message{
		{Role: "user", Content: "make a"},
		{Role: "assistant", Content: "Made a."},
		{Role: "user", Content: "make b"},
		{Role: "assistant", Content: "Made b."},
	}
	rounds := [][]agent.Event{briefRound(userBrief{Text: "make a"}), briefRound(userBrief{Text: "make b"})}
	if err := saveAgentToDisk(session, id, "", "Stale", msgs, rounds); err != nil {
		t.Fatal(err)
	}
	s := New("0")
	for _, body := range []string{
		`{"turnIndex":2,"shown":6}`,                 // the window still shows turns another window reverted
		`{"turnIndex":1,"shown":4}`,                 // a reply, not the user's message
		`{"turnIndex":4,"shown":4}`,                 // past the end
		`{"turnIndex":2,"shown":4,"text":"make c"}`, // another window went back to make b and sent make c
	} {
		code, payload := callAgentAPI(t, s.handleAgentRevert, http.MethodPost, session, id, body)
		if code != http.StatusConflict || payload["stale"] != true {
			t.Errorf("%s: %d %v, want 409 with stale set", body, code, payload)
		}
	}
	if _, kept, _, _ := loadAgentFromDisk(session, id); len(kept) != 4 {
		t.Fatalf("a refused revert cut the chat to %d messages", len(kept))
	}
	if code, payload := callAgentAPI(t, s.handleAgentRevert, http.MethodPost, session, id, `{"turnIndex":2,"shown":4,"text":"make b"}`); code != http.StatusOK {
		t.Fatalf("revert of make b: %d %v", code, payload)
	}

	// A long message (a pasted log, say) goes back like a short one.
	long := strings.Repeat("a long pasted log line\n", 8000)
	msgs = append(msgs[:2], llm.Message{Role: "user", Content: long}, llm.Message{Role: "assistant", Content: "Read it."})
	if err := saveAgentToDisk(session, id, "", "Stale", msgs, rounds[:1]); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"turnIndex": 2, "shown": 4, "text": long})
	if code, payload := callAgentAPI(t, s.handleAgentRevert, http.MethodPost, session, id, string(body)); code != http.StatusOK {
		t.Fatalf("revert of a %d-byte message: %d %v", len(long), code, payload["error"])
	}
}

// The chat shows each message as the user wrote it: the brief its turn kept,
// or for a chat from before briefs were kept, the stored text without the
// attached files' contents. The rounds the chat gets carry no brief events.
func TestChatShowsTheMessageAsTheUserWroteIt(t *testing.T) {
	openTestStore(t)
	session, id := "sess-brief", "agent-brief"
	files := []json.RawMessage{json.RawMessage(`{"type":"file","project":"site","path":"index.html","isDir":false}`)}
	msgs := []llm.Message{
		{Role: "user", Content: attached("old chat, file attached")},
		{Role: "assistant", Content: "Done."},
		{Role: "user", Content: attached("make b")},
		{Role: "assistant", Content: "Made b."},
	}
	rounds := [][]agent.Event{
		{{Type: "notice", Content: "turn a"}},
		briefRound(userBrief{Text: "make b", Files: files, Images: 1}, agent.Event{Type: "notice", Content: "turn b"}),
	}
	if err := saveAgentToDisk(session, id, "", "Brief", msgs, rounds); err != nil {
		t.Fatal(err)
	}
	s := New("0")
	code, payload := callAgentAPI(t, s.handleAgent, http.MethodGet, session, id, "")
	if code != http.StatusOK {
		t.Fatalf("GET: %d %v", code, payload)
	}
	got, _ := json.Marshal(payload["messages"])
	var shown []struct {
		Role  string          `json:"role"`
		Brief json.RawMessage `json:"brief"`
	}
	_ = json.Unmarshal(got, &shown)
	if len(shown) != 4 {
		t.Fatalf("messages %s", got)
	}
	if want := `{"text":"old chat, file attached"}`; !sameJSON(string(shown[0].Brief), want) {
		t.Errorf("old message's brief %s, want %s", shown[0].Brief, want)
	}
	if want := `{"text":"make b","files":[{"type":"file","project":"site","path":"index.html","isDir":false}],"images":1}`; !sameJSON(string(shown[2].Brief), want) {
		t.Errorf("make b's brief %s, want %s", shown[2].Brief, want)
	}
	if shown[1].Brief != nil || shown[3].Brief != nil {
		t.Errorf("replies carry a brief: %s", got)
	}
	events, _ := json.Marshal(payload["events"])
	if strings.Contains(string(events), briefEventType) || !strings.Contains(string(events), "turn b") {
		t.Errorf("rounds sent to the chat: %s", events)
	}
}
