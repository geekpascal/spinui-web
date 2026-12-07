# SpinUI developer guide

This document explains how SpinUI is put together — the architecture, the agent loop, and where to look when you want to change something.

---

## Table of contents

1. [What is SpinUI?](#what-is-spinui)
2. [Core architecture](#core-architecture)
3. [Agent mechanics and loop](#agent-mechanics-and-loop)
4. [Projects and workspaces](#projects-and-workspaces)
5. [Advanced features](#advanced-features)
6. [File-by-file walkthrough](#file-by-file-walkthrough)
7. [HTTP API](#http-api)
8. [Extending SpinUI](#extending-spinui)

---

## What is SpinUI?

SpinUI is an agentic harness for spinning up great UI: a coding agent plus the IDE you need to supervise it. You give it a task; it plans, writes files, runs commands, and iterates on its own errors — all inside a workspace you control and can inspect at every step.

```
You ──task──► SpinUI agent ──messages──► LLM
                    ▲                     │
                    │                     ▼
                    └──auto-feedback◄─ tool calls / execution
                         (git & linters)
```

---

## Core architecture

A **Go backend** handles orchestration, tool execution, and file serving. A **vanilla-JS web IDE** (no build step) provides the explorer, editor, terminal, preview, and chat.

### Workspace isolation

Each session gets its own folder. By default these live under your OS config directory; set `SPINUI_DATA_DIR=./generated` in `.env` to keep them in the project during development. Nothing is deleted automatically; set `SPINUI_RETENTION_DAYS` to prune session folders nobody has touched for that many days.

### Git version control

What a turn does with git depends on whose repository the project is (`internal/tools/turns.go`, `internal/agent/git_commit.go`):

- **A repository SpinUI created** — a project it made, or a folder with no git that it initialized (marked by `spinui.created` in the repo's config, or a root commit of its own) — gets **one commit per task**, when the turn ends, with one message for the whole task. With `SPINUI_AUTO_ROLLBACK=1` it commits after every step instead, because a failed test rolls back to the last commit.
- **A repository the user brought** — opened or cloned — is **never committed to**. The changes wait in `git status`. The open project's state at the start and end of each turn is recorded as `git_checkpoint` events (hidden refs, not commits), and undo puts the files back from them.

Some details that keep this safe:

- **Every repo SpinUI creates starts with a `SpinUI: initial state` commit**, empty but for the `.gitignore` SpinUI wrote. Without it the agent's first commit would be the root, and "restore the state before this commit" would have no parent to resolve.
- **Each agent turn snapshots the user's uncommitted work first** — as a commit object under the hidden ref `refs/spinui/baseline/…`, built with a throwaway index, so the user's branch, index and files are untouched (`internal/tools/snapshot.go`). A turn's commit unstages the user's pending changes the agent did not touch, so they stay theirs and uncommitted. Every undo first saves the current state under `refs/spinui/safety/…`.
- **Packages and secrets are never committed.** Every `git add` SpinUI runs gets an extra excludes file for that one command: the user's global excludes plus `neverStaged` (`node_modules/`, `.venv/`, `venv/`, `__pycache__/`, `*.pyc`, `.DS_Store`, `.spinui`), and for a commit also `neverCommitted` (`.env*` but not `.env.example`, `*.pem`). Snapshots keep secrets — local refs, never pushed — so undo can restore a `.env`. The project's `.gitignore` still wins, tracked files still stage, and the user's own git is unchanged.
- **`.spinui/` goes into the user's `.gitignore`** at the end of the first turn that creates the folder (`ignoreSpinUIFolder`), and stays in `.git/info/exclude` before that.

---

## Agent mechanics and loop

The orchestrator in `internal/agent/` runs a state machine:

1. **State gathering** — read the workspace structure, the current plan, design guidelines, and the latest lint feedback.
2. **Context trim** — summarize and trim history so the model sees only what matters (`internal/summarize/`, `internal/llm/trim.go`).
3. **Execution** — the model replies with a message or calls a tool (`write_file`, `edit_file`, `run_command`, `grep_files`, `fetch_url`, `web_search`, …).
4. **Validation** — after writes, linters run; any errors are fed back as system messages for the next turn (`internal/agent/selfheal.go`, `lint_feedback.go`).

Loop safety lives in `loopguard.go` (detects repeated no-progress turns) and `salvage.go` (recovers usable output from a failed or truncated turn).

---

## Projects and workspaces

A **project** is a top-level folder the agent works in. There are two kinds:

- **Workspace projects** live inside the session folder. Created from the start screen or by the agent itself.
- **Opened folders** live anywhere on your machine and are recorded in `.mounts.json` inside the session folder. `internal/tools/mounts.go` maps a project name to its real path, and `Workspace.Resolve` transparently routes paths into it.

Path resolution refuses anything that escapes the workspace root or a mounted folder — see `pathWithinAllowedRoots` in `internal/tools/mounts.go`.

---

## Advanced features

### Task planner (`.spinui/plan.md`)

The `manage_plan` tool requires the agent to keep a structured markdown checklist. The UI renders it as a reviewable plan: you can edit steps, approve, or send it back for revision before any code is written.

### Surgical edits

SpinUI pushes models toward `edit_file` (targeted search-and-replace) over rewriting whole files. It is faster, cheaper, avoids truncation, and produces clean diffs.

### Consent-gated execution

Reads and writes run automatically. Shell commands queue in a **Pending approval** state until you approve or deny them (`internal/agent/approval.go`, `internal/server/approvals.go`).

### Undo: two directions

SpinUI has two ways to go back, and they are deliberately different:

| | Reverting a chat turn | File history |
| --- | --- | --- |
| Trigger | The undo arrow on any of your messages | The history icon in the Explorer header |
| Undoes | Conversation **and** files | Files only |
| Granularity | Turn boundaries | Any commit |
| Afterwards | The prompt returns to the composer, ready to edit and resend | The chat is untouched, so you can ask for something different |

Reverting a turn drops every later message and puts each affected project back (`undoTargets` in `internal/server/sessions.go`). A repository SpinUI created goes back to the state before that turn's first commit (`RollbackBefore`). A repository the user brought has no such commits, so the files the turns changed are put back from their checkpoints (`UndoTurns`): edits reverted, deletions restored, created files removed, and nothing else touched — not the branch, the index, or files changed since. Edit-and-resend is just this plus retyping: because the history was already truncated server-side, the edited prompt arrives as an ordinary next turn.

File history (`GET /api/git/log`, `POST /api/git/rollback`) is for when the chat isn't the right unit — you want the files as they were three commits ago without losing the discussion. It saves any uncommitted edits under `refs/spinui/safety/…` before resetting, so the rollback is itself reversible.

`RollbackBefore` and File history are `git reset --hard` + `git clean -fd` underneath. Ignored files (`node_modules`, `.env`) survive; anything else that isn't committed does not. `UndoTurns` rewrites only the files the turns changed.

### Live preview

`internal/server/preview_mode.go` detects the project type (static, Node, Go, Python) and either serves files directly or starts a dev server, then proxies it into the preview pane.

---

## File-by-file walkthrough

- **`main.go`** — entry point. Loads env, prunes old sessions, and either runs a one-shot CLI task or starts the web server.
- **`internal/server/`** — HTTP API, static assets, NDJSON event streaming, preview proxying, and file operations.
  - `server.go` — routes and the chat streaming endpoint.
  - `projects.go` — project listing, tree, file read/write, deletion.
  - `project_create.go` — creating projects and opening local folders.
  - `githistory.go` — commit log and manual rollback.
  - `sessions.go` — agent persistence and chat-turn revert.
  - `preview_*.go`, `devserver.go` — the preview pipeline.
- **`internal/agent/`** — the orchestrator: prompts, context assembly, event stream, self-healing, loop guards, plan approval, git commits.
- **`internal/tools/`** — the tool implementations the model calls, plus workspace scoping and the undo service.
- **`internal/llm/`** — provider clients, retries, history trimming, vision support.
- **`internal/store/`** — SQLite persistence for sessions, agents, and message history.
- **`internal/server/web/`** — the front end. `app.js` is the bulk of it; `js/start.js` owns the start screen and project chrome, `js/history.js` the file-history dialog; `css/` is split by concern.

---

## HTTP API

Selected endpoints (all JSON):

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/projects?session=` | List projects in a session |
| `POST` | `/api/project/create` | Create an empty project (`{sessionId, name}`) |
| `POST` | `/api/project/open` | Open a local folder (`{sessionId, path, name?}`) |
| `DELETE` | `/api/project?session=&project=` | Delete a project, or unmount an opened folder |
| `GET` | `/api/project/tree` | File tree for a project |
| `GET`/`PUT` | `/api/project/file` | Read and write a file |
| `POST` | `/api/chat` | Run the agent; streams NDJSON events |
| `POST` | `/api/command/approve` | Approve or deny a pending shell command |
| `POST` | `/api/plan/approve` | Approve or revise a plan |
| `GET` | `/api/git/log?session=&project=` | Commit history for a project |
| `POST` | `/api/git/rollback` | Restore files to a commit (`{sessionId, project, commit}`) |
| `POST` | `/api/agent/revert` | Undo a chat turn and its file changes (`{turnIndex}`) |
| `GET` | `/api/health` | Health and configured providers |

---

## Extending SpinUI

**Tools without code: MCP and skills.** Most new capabilities don't need a Go change. An MCP server's tools reach the agent through `internal/mcp` (the `tools.ExternalTools` hook in `internal/tools/external.go`), with approval for untrusted servers. A skill (`internal/skills`) is a `SKILL.md` folder the agent loads through the `use_skill` tool when a task matches its description.

**Adding a tool.** Implement the `Tool` interface in `internal/tools/`, register it in `NewRegistry` (`tools.go`), and describe it in the system prompt (`internal/agent/prompt.go`) so the model knows when to reach for it.

**Adding a provider.** Add a `ProviderConfig` entry in `internal/llm/client.go`. OpenAI-compatible APIs need only a base URL and model list; anything else needs its own client, as Anthropic has in `anthropic.go`.

**Front-end changes.** There is no build step — edit `web/app.js`, `web/js/*.js`, and `web/css/*.css` directly and reload. New JS modules go in `web/js/` and are loaded from `index.html` before `app.js`.
