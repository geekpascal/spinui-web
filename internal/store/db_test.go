package store

import (
	"database/sql"
	"errors"
	"testing"

	"spinui/internal/agent"
	"spinui/internal/llm"
)

// setupTestDB opens an in-memory SQLite, applies the schema, and sets the
// package-level DB variable. Caller is responsible for tearDownTestDB().
func setupTestDB(t *testing.T) {
	t.Helper()

	// Bypass the real disk path — point SPINUI_DATA_DIR at a temp dir that
	// doesn't exist so Open() creates it and the SQLite file inside it.
	td := t.TempDir()
	t.Setenv("SPINUI_DATA_DIR", td)

	if err := Open(); err != nil {
		t.Fatalf("Open(): %v", err)
	}
}

func tearDownTestDB(t *testing.T) {
	t.Helper()
	if err := Close(); err != nil {
		t.Errorf("Close(): %v", err)
	}
	DB = nil
}

func TestSaveAndLoadAgent(t *testing.T) {
	setupTestDB(t)
	defer tearDownTestDB(t)

	session := "test-session"
	agentID := "agent-1"
	project := "my-app"
	title := "Test Agent"

	msgs := []llm.Message{
		{Role: "user", Content: "hello"},
		{Role: "assistant", Content: "hi there"},
	}

	evts := [][]agent.Event{
		{{Type: "tool_call", Name: "write_file", Args: `{"path":"test"}`}},
		{{Type: "tool_result", Name: "read_file", Output: "contents"}},
	}

	if err := SaveAgent(session, agentID, project, title, msgs, evts); err != nil {
		t.Fatalf("SaveAgent(): %v", err)
	}

	meta, loadedMsgs, loadedEvts, err := LoadAgent(session, agentID)
	if err != nil {
		t.Fatalf("LoadAgent(): %v", err)
	}

	if meta.ID != agentID {
		t.Errorf("meta.ID = %q, want %q", meta.ID, agentID)
	}
	if meta.Title != title {
		t.Errorf("meta.Title = %q, want %q", meta.Title, title)
	}
	if meta.Project != project {
		t.Errorf("meta.Project = %q, want %q", meta.Project, project)
	}
	if meta.CreatedAt == "" {
		t.Error("meta.CreatedAt should not be empty")
	}
	if meta.UpdatedAt == "" {
		t.Error("meta.UpdatedAt should not be empty")
	}

	if len(loadedMsgs) != 2 {
		t.Fatalf("len(messages) = %d, want 2", len(loadedMsgs))
	}
	if loadedMsgs[0].Role != "user" || loadedMsgs[0].Content != "hello" {
		t.Errorf("first message: %+v", loadedMsgs[0])
	}

	if len(loadedEvts) != 2 {
		t.Fatalf("len(event rounds) = %d, want 2", len(loadedEvts))
	}
}

func TestLoadAgentNotFound(t *testing.T) {
	setupTestDB(t)
	defer tearDownTestDB(t)

	_, _, _, err := LoadAgent("session", "no-such-agent")
	if err == nil {
		t.Fatal("expected error for non-existent agent")
	}
	if err != sql.ErrNoRows {
		t.Errorf("expected sql.ErrNoRows, got %v", err)
	}
}

func TestAgentExists(t *testing.T) {
	setupTestDB(t)
	defer tearDownTestDB(t)

	if AgentExists("s", "a") {
		t.Error("AgentExists should return false before save")
	}

	if err := SaveAgent("s", "a", "p", "T", nil, nil); err != nil {
		t.Fatalf("SaveAgent(): %v", err)
	}

	if !AgentExists("s", "a") {
		t.Error("AgentExists should return true after save")
	}

	if AgentExists("other-session", "a") {
		t.Error("AgentExists should be scoped to session")
	}
}

func TestListAgents(t *testing.T) {
	setupTestDB(t)
	defer tearDownTestDB(t)

	session := "list-session"

	// Empty list
	agents, err := ListAgents(session)
	if err != nil {
		t.Fatalf("ListAgents(): %v", err)
	}
	if len(agents) != 0 {
		t.Fatalf("expected 0 agents, got %d", len(agents))
	}

	// Add two agents
	if err := SaveAgent(session, "a1", "", "First", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := SaveAgent(session, "a2", "proj", "Second", nil, nil); err != nil {
		t.Fatal(err)
	}

	agents, err = ListAgents(session)
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 2 {
		t.Fatalf("expected 2 agents, got %d", len(agents))
	}

	// Both agents should be present (ordering by updated_at may tie in fast tests)
	found := map[string]bool{}
	for _, a := range agents {
		found[a.Title] = true
	}
	if !found["First"] || !found["Second"] {
		t.Errorf("missing expected agents, got: %+v", agents)
	}

	// Other session should still be empty
	other, _ := ListAgents("other-session")
	if len(other) != 0 {
		t.Errorf("cross-session leak: got %d agents", len(other))
	}
}

func TestSaveAgentUpdate(t *testing.T) {
	setupTestDB(t)
	defer tearDownTestDB(t)

	session := "update-session"
	agentID := "update-me"

	// Initial save
	if err := SaveAgent(session, agentID, "old-proj", "Old Title",
		[]llm.Message{{Role: "user", Content: "v1"}},
		nil,
	); err != nil {
		t.Fatal(err)
	}

	// Update with new project, title, and messages
	if err := SaveAgent(session, agentID, "new-proj", "New Title",
		[]llm.Message{{Role: "user", Content: "v2"}},
		nil,
	); err != nil {
		t.Fatal(err)
	}

	meta, msgs, _, err := LoadAgent(session, agentID)
	if err != nil {
		t.Fatal(err)
	}

	if meta.Title != "New Title" {
		t.Errorf("Title = %q, want %q", meta.Title, "New Title")
	}
	if meta.Project != "new-proj" {
		t.Errorf("Project = %q, want %q", meta.Project, "new-proj")
	}
	if len(msgs) != 1 || msgs[0].Content != "v2" {
		t.Errorf("messages not updated: %+v", msgs)
	}
}

func TestSaveAgentEmptyTitleKeepsOld(t *testing.T) {
	setupTestDB(t)
	defer tearDownTestDB(t)

	if err := SaveAgent("s", "a", "p", "Original", nil, nil); err != nil {
		t.Fatal(err)
	}
	// Empty title should preserve the original (CASE WHEN logic)
	if err := SaveAgent("s", "a", "", "", nil, nil); err != nil {
		t.Fatal(err)
	}

	meta, _, _, err := LoadAgent("s", "a")
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title != "Original" {
		t.Errorf("Title = %q, want %q", meta.Title, "Original")
	}
}

func TestDBPath(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	_ = Open()
	defer func() { Close(); DB = nil }()

	p := DBPath()
	if p == "" {
		t.Error("DBPath should not be empty")
	}
	t.Logf("db path: %s", p)
}

func TestSaveAgentEmptyEventsClearsEventRounds(t *testing.T) {
	setupTestDB(t)
	defer tearDownTestDB(t)

	evts := [][]agent.Event{{{Type: "step", Step: 1}}}
	if err := SaveAgent("s1", "a1", "p", "T", []llm.Message{{Role: "user", Content: "hi"}}, evts); err != nil {
		t.Fatal(err)
	}
	// Passing nil leaves events untouched.
	if err := SaveAgent("s1", "a1", "p", "T", []llm.Message{{Role: "user", Content: "hi"}}, nil); err != nil {
		t.Fatal(err)
	}
	_, _, loaded, err := LoadAgent("s1", "a1")
	if err != nil || len(loaded) != 1 {
		t.Fatalf("nil events should preserve event_rounds, got len=%d err=%v", len(loaded), err)
	}
	// Passing an explicit empty slice clears event_rounds (revert to turn 0).
	if err := SaveAgent("s1", "a1", "p", "T", []llm.Message{}, [][]agent.Event{}); err != nil {
		t.Fatal(err)
	}
	_, _, loaded, err = LoadAgent("s1", "a1")
	if err != nil || len(loaded) != 0 {
		t.Fatalf("empty events slice should clear event_rounds, got len=%d err=%v", len(loaded), err)
	}
}

// Saving an agent under a session other than its own is refused, and leaves
// the owner's chat as it was: the IDE once reused another session's chat id,
// and the save replaced that session's messages.
func TestSaveAgentEnforcesSessionOwnership(t *testing.T) {
	setupTestDB(t)
	defer tearDownTestDB(t)

	msgs := []llm.Message{{Role: "user", Content: "mine"}}
	evts := [][]agent.Event{{{Type: "step", Step: 1}}}
	if err := SaveAgent("owner-session", "shared-id", "p", "Mine", msgs, evts); err != nil {
		t.Fatal(err)
	}
	err := SaveAgent("other-session", "shared-id", "q", "Theirs",
		[]llm.Message{{Role: "user", Content: "theirs"}}, nil)
	if !errors.Is(err, ErrOtherSession) {
		t.Fatalf("saving under another session: err = %v, want ErrOtherSession", err)
	}
	meta, loadedMsgs, loadedEvts, err := LoadAgent("owner-session", "shared-id")
	if err != nil {
		t.Fatalf("owner agent vanished: %v", err)
	}
	if meta.Title != "Mine" || len(loadedMsgs) != 1 || loadedMsgs[0].Content != "mine" || len(loadedEvts) != 1 {
		t.Fatalf("the other session's save changed the owner's chat: %+v %+v evts=%d", meta, loadedMsgs, len(loadedEvts))
	}
	if _, _, _, err := LoadAgent("other-session", "shared-id"); err != sql.ErrNoRows {
		t.Fatalf("the agent shows up in the other session: err = %v", err)
	}
}

func TestDeleteAgentEnforcesSessionOwnership(t *testing.T) {
	setupTestDB(t)
	defer tearDownTestDB(t)

	msgs := []llm.Message{{Role: "user", Content: "secret"}}
	evts := [][]agent.Event{{{Type: "step", Step: 1}}}
	if err := SaveAgent("owner-session", "shared-id", "p", "T", msgs, evts); err != nil {
		t.Fatal(err)
	}
	// Attempting to delete from a different session must not wipe owner's messages or events.
	if err := DeleteAgent("other-session", "shared-id"); err != nil {
		t.Fatal(err)
	}
	_, loadedMsgs, loadedEvts, err := LoadAgent("owner-session", "shared-id")
	if err != nil {
		t.Fatalf("owner agent vanished: %v", err)
	}
	if len(loadedMsgs) != 1 || len(loadedEvts) != 1 {
		t.Fatalf("wrong-session delete wiped messages/events: msgs=%d evts=%d", len(loadedMsgs), len(loadedEvts))
	}
}
