// Package localrun runs the SpinUI agent against a folder on this machine,
// outside the web server: the terminal UI and `spinui run` both use it.
//
// The folder is mounted into a per-folder session workspace exactly as the web
// IDE's "Open folder" does, so the agent sees it as one project, edits it in
// place, and commits its changes there.
package localrun

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"spinui/internal/agent"
	"spinui/internal/config"
	"spinui/internal/llm"
	"spinui/internal/manage"
	"spinui/internal/store"
	"spinui/internal/tools"
)

const terminalAgentID = "terminal"

// Saved terminal chats.
//
// Each terminal session saves its conversation after every turn as a chat of
// its own, "terminal-<folder session>-<launch>". Two sessions open on one
// folder (two terminal tabs, say) then never overwrite each other's: with one
// chat per folder, whichever finished a turn last replaced the other's.
// --resume carries on in the folder's most recently saved chat, and /restart
// hands its chat on to the new process. Chats saved when there was one per
// folder are "terminal-<folder session>" and resume the same way.

// folderChatID is the ID every terminal chat for this folder starts with, and
// the whole ID of the one chat a folder had before chats were per session.
// Agent IDs are unique across the whole database, so it includes the folder's
// session: a shared "terminal" ID let one folder's chat overwrite another's.
func (s *Session) folderChatID() string {
	return terminalAgentID + "-" + s.sessionID
}

// isFolderChat reports whether id is one of this folder's terminal chats.
func (s *Session) isFolderChat(id string) bool {
	base := s.folderChatID()
	return id == base || strings.HasPrefix(id, base+"-")
}

// newChatID names a chat for a session starting now on the folder whose
// session is sessionID.
func newChatID(sessionID string) string {
	return terminalAgentID + "-" + sessionID + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
}

// savedChatID is the store ID this session saves its conversation under.
func (s *Session) savedChatID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.chatID
}

// latestChat is the ID of the folder's most recently saved terminal chat, or
// "" when it has none.
func (s *Session) latestChat() string {
	agents, err := store.ListAgents(s.sessionID) // most recently updated first
	if err != nil {
		return ""
	}
	for _, a := range agents {
		if s.isFolderChat(a.ID) {
			return a.ID
		}
	}
	return ""
}

// Session is one folder opened in the terminal: its tool registry, model
// client and the conversation so far.
type Session struct {
	Dir       string // absolute folder path
	Project   string // the folder's project name inside the workspace
	Registry  *tools.Registry
	sessionID string

	mu      sync.Mutex
	client  *llm.Client
	history []llm.Message
	chatID  string // the saved chat this session's turns go to
}

// Open mounts dir and prepares a model client from the environment.
func Open(dir string) (*Session, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("cannot open %s: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is a file, not a folder", dir)
	}

	sessionID := sessionIDFor(abs)
	ws, err := tools.NewWorkspace(sessionID)
	if err != nil {
		return nil, err
	}
	name, ok := ws.FindMountByPath(abs)
	if !ok {
		name = ws.UniqueProjectName(tools.DeriveMountName(abs))
		if err := ws.MountProject(name, abs); err != nil {
			return nil, err
		}
	}

	reg, err := tools.NewRegistry(sessionID)
	if err != nil {
		return nil, err
	}
	if err := reg.ReloadMounts(); err != nil {
		return nil, err
	}
	reg.SetActiveProject(name)
	reg.SetActiveAgent(terminalAgentID)
	manage.Register(reg)

	s := &Session{Dir: abs, Project: name, Registry: reg, sessionID: sessionID, chatID: newChatID(sessionID)}
	cfg, err := DefaultConfig()
	if err != nil {
		return nil, err
	}
	s.setClient(cfg)
	return s, nil
}

// sessionIDFor gives each folder its own stable workspace, so its memory and
// plan survive between terminal sessions without mixing projects.
func sessionIDFor(abs string) string {
	sum := sha256.Sum256([]byte(abs))
	return "local-" + hex.EncodeToString(sum[:])[:16]
}

// DefaultConfig picks the model: SPINUI_PROVIDER / SPINUI_MODEL when set,
// otherwise the first provider that has an API key configured.
func DefaultConfig() (llm.Config, error) {
	provider := strings.TrimSpace(os.Getenv("SPINUI_PROVIDER"))
	model := strings.TrimSpace(os.Getenv("SPINUI_MODEL"))
	if provider == "" {
		for _, p := range ConfiguredProviders() {
			provider = p.ID
			break
		}
	}
	if provider == "" {
		return llm.Config{}, fmt.Errorf("no model provider is configured — run `spinui setup` to add an API key or pick a local model")
	}
	if provider == "deepseek" && model == "" {
		model = strings.TrimSpace(os.Getenv("DEEPSEEK_MODEL"))
	}
	return llm.ResolveConfig(llm.Config{Provider: provider, Model: model})
}

// ConfiguredProviders lists providers with a usable key in the environment,
// then local models when a local server with a tool-capable model is running.
func ConfiguredProviders() []llm.Provider {
	config.Refresh()
	var out []llm.Provider
	for _, p := range llm.Providers() {
		if p.ID == llm.LocalProviderID {
			if local := llm.LocalProvider(context.Background()); local.Configured {
				out = append(out, local)
			}
			continue
		}
		if p.EnvKey == "" {
			continue
		}
		v := strings.TrimSpace(os.Getenv(p.EnvKey))
		if v == "" || strings.Contains(strings.ToLower(v), "your-") {
			continue
		}
		out = append(out, p)
	}
	return out
}

func (s *Session) setClient(cfg llm.Config) {
	client := llm.NewClientFromConfig(cfg)
	s.mu.Lock()
	s.client = client
	s.mu.Unlock()
	s.Registry.SetLLMClient(client)
}

// Config is the active provider/model (the API key is never shown).
func (s *Session) Config() llm.Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.client.Config()
}

// SetModel switches provider and/or model for later turns.
func (s *Session) SetModel(provider, model string) error {
	config.Refresh() // a key saved since the last turn
	cfg, err := llm.ResolveConfig(llm.Config{Provider: provider, Model: model})
	if err != nil {
		return err
	}
	s.setClient(cfg)
	return nil
}

// Reset forgets the conversation (files on disk are untouched) and deletes
// this session's saved chat. Other sessions' chats for the folder stay.
func (s *Session) Reset() {
	s.mu.Lock()
	s.history = nil
	s.mu.Unlock()
	if s.sessionID != "" && store.EnsureOpen() == nil {
		_ = store.DeleteAgent(s.sessionID, s.savedChatID())
	}
}

// HasSaved reports whether a terminal conversation is saved in SQLite for
// this folder, by this session or another.
func (s *Session) HasSaved() bool {
	if s.sessionID == "" || store.EnsureOpen() != nil {
		return false
	}
	id := s.latestChat()
	if id == "" {
		return false
	}
	_, msgs, _, err := store.LoadAgent(s.sessionID, id)
	return err == nil && len(msgs) > 0
}

// LoadSaved restores the folder's most recently saved terminal conversation
// from SQLite into memory and returns its turns. Later turns go to that same
// chat, so it carries on rather than starting a copy; a session still open on
// it elsewhere would then share it.
func (s *Session) LoadSaved() ([]llm.Message, error) {
	if s.sessionID == "" {
		return nil, nil
	}
	if err := store.EnsureOpen(); err != nil {
		return nil, err
	}
	id := s.latestChat()
	if id == "" {
		return nil, nil
	}
	_, loaded, _, err := store.LoadAgent(s.sessionID, id)
	if err != nil {
		return nil, err
	}
	msgs := make([]llm.Message, 0, len(loaded))
	for _, m := range loaded {
		if m.Role == "user" || m.Role == "assistant" {
			msgs = append(msgs, llm.Message{Role: m.Role, Content: llm.MessageString(m)})
		}
	}
	s.mu.Lock()
	s.history = msgs
	s.chatID = id
	s.mu.Unlock()
	return msgs, nil
}

func (s *Session) persistHistory(history []llm.Message) {
	if s.sessionID == "" || len(history) == 0 {
		return
	}
	if err := store.EnsureOpen(); err != nil {
		return
	}
	title := "Terminal chat"
	for _, m := range history {
		if m.Role == "user" {
			if txt := strings.TrimSpace(llm.MessageString(m)); txt != "" {
				txt = strings.Join(strings.Fields(txt), " ")
				if len(txt) > 48 {
					txt = txt[:47] + "…"
				}
				title = txt
				break
			}
		}
	}
	_ = store.SaveAgent(s.sessionID, s.savedChatID(), s.Project, title, history, nil)
}

// Turns reports how many user turns the conversation holds.
func (s *Session) Turns() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.history) / 2
}

// Run sends one user turn through the agent. approve is consulted before
// shell commands, plan execution and follow-up questions; onEvent receives the
// live event stream. Returns the agent's final answer.
func (s *Session) Run(ctx context.Context, task string, onEvent agent.EventHandler, approve agent.ApprovalHandler) (string, error) {
	return s.RunWithImages(ctx, task, nil, onEvent, approve)
}

// RunWithImages is Run with images attached to the message, for a model that
// can see them. The conversation keeps only the text, so later turns don't
// send the images again.
func (s *Session) RunWithImages(ctx context.Context, task string, images []llm.StoredImage, onEvent agent.EventHandler, approve agent.ApprovalHandler) (string, error) {
	// Read the settings again: a key saved since spinui started (spinui setup
	// in another terminal, the IDE's Settings) is sent from this turn on.
	config.Refresh()
	s.mu.Lock()
	client := s.client
	prev := append([]llm.Message(nil), s.history...)
	s.mu.Unlock()

	// The agent snapshots the user's uncommitted work at the start of the turn
	// (hidden ref, nothing committed on their branch) — see agent.RunWithMessages.
	ag := agent.New(client, s.Registry)
	ag.SetApprovalHandler(approve)

	msg := llm.BuildVisionMessage(agent.WorkspaceContextPrefix(s.Project)+"]\n\n"+task, images)
	answer, err := ag.RunWithMessages(ctx, append(prev, msg), onEvent)

	if strings.TrimSpace(answer) != "" {
		s.mu.Lock()
		s.history = append(s.history,
			llm.Message{Role: "user", Content: task},
			llm.Message{Role: "assistant", Content: answer},
		)
		snapshot := append([]llm.Message(nil), s.history...)
		s.mu.Unlock()
		s.persistHistory(snapshot)
	}
	return answer, err
}

// SuggestNext asks the session's model, on its quick path, for the message
// the user is most likely to send after the turn recap sums up (see
// agent.SuggestNext). "" means no clear next step.
func (s *Session) SuggestNext(ctx context.Context, recap *agent.TurnRecap) (string, error) {
	s.mu.Lock()
	client := s.client
	s.mu.Unlock()
	return agent.SuggestNext(ctx, client, recap)
}

// ── Approval argument helpers ──────────────────────────────────────────────

type commandArgs struct {
	Command string `json:"command"`
	Cwd     string `json:"cwd,omitempty"`
}

// CommandArgs returns the command and working folder of a run_command call.
func CommandArgs(args string) (command, cwd string) {
	var a commandArgs
	_ = json.Unmarshal([]byte(args), &a)
	return a.Command, a.Cwd
}

// RebuildCommandArgs encodes an (edited) command for run_command.
func RebuildCommandArgs(command, cwd string) string {
	raw, _ := json.Marshal(commandArgs{Command: command, Cwd: cwd})
	return string(raw)
}

type planArgs struct {
	Action  string `json:"action"`
	Content string `json:"content"`
}

// IsPlanSet reports whether a manage_plan call proposes or updates the plan.
func IsPlanSet(args string) bool {
	var a planArgs
	_ = json.Unmarshal([]byte(args), &a)
	return strings.EqualFold(strings.TrimSpace(a.Action), "set")
}

// PlanContent returns the markdown of a manage_plan set call.
func PlanContent(args string) string {
	var a planArgs
	_ = json.Unmarshal([]byte(args), &a)
	return strings.TrimSpace(a.Content)
}

// RebuildPlanArgs encodes a plan (optionally with the user's change requests).
func RebuildPlanArgs(content string) string {
	raw, _ := json.Marshal(planArgs{Action: "set", Content: content})
	return string(raw)
}
