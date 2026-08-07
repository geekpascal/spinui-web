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

SpinUI is a coding agent plus the IDE you need to supervise it. You give it a task; it plans, writes files, runs commands, and iterates on its own errors — all inside a workspace you control and can inspect at every step.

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

Each session gets its own folder. By default these live under your OS config directory; set `SPINUI_DATA_DIR=./generated` in `.env` to keep them in the project during development. Session folders older than 7 days are pruned at startup.

### Git version control

SpinUI initializes a local git repo in each workspace. Every file-modifying tool call is committed, which is what makes the revert-to-any-step timeline in the UI work.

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

### Task planner (`.agent/plan.md`)

The `manage_plan` tool requires the agent to keep a structured markdown checklist. The UI renders it as a reviewable plan: you can edit steps, approve, or send it back for revision before any code is written.

### Surgical edits

SpinUI pushes models toward `edit_file` (targeted search-and-replace) over rewriting whole files. It is faster, cheaper, avoids truncation, and produces clean diffs.

### Consent-gated execution

Reads and writes run automatically. Shell commands queue in a **Pending approval** state until you approve or deny them (`internal/agent/approval.go`, `internal/server/approvals.go`).

### Live preview

`internal/server/preview_mode.go` detects the project type (static, Node, Go, Python) and either serves files directly or starts a dev server, then proxies it into the preview pane.

---

## File-by-file walkthrough

- **`main.go`** — entry point. Loads env, prunes old sessions, and either runs a one-shot CLI task or starts the web server.
- **`internal/server/`** — HTTP API, static assets, NDJSON event streaming, preview proxying, and file operations.
  - `server.go` — routes and the chat streaming endpoint.
  - `projects.go` — project listing, tree, file read/write, deletion.
  - `project_create.go` — creating projects and opening local folders.
  - `preview_*.go`, `devserver.go` — the preview pipeline.
- **`internal/agent/`** — the orchestrator: prompts, context assembly, event stream, self-healing, loop guards, plan approval, git commits.
- **`internal/tools/`** — the tool implementations the model calls, plus workspace scoping and the undo service.
- **`internal/llm/`** — provider clients, retries, history trimming, vision support.
- **`internal/store/`** — SQLite persistence for sessions, agents, and message history.
- **`internal/server/web/`** — the front end. `app.js` is the bulk of it; `js/start.js` owns the start screen and project chrome; `css/` is split by concern.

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
| `GET` | `/api/health` | Health and configured providers |

---

## Extending SpinUI

**Adding a tool.** Implement the `Tool` interface in `internal/tools/`, register it in `NewRegistry` (`tools.go`), and describe it in the system prompt (`internal/agent/prompt.go`) so the model knows when to reach for it.

**Adding a provider.** Add a `ProviderConfig` entry in `internal/llm/client.go`. OpenAI-compatible APIs need only a base URL and model list; anything else needs its own client, as Anthropic has in `anthropic.go`.

**Front-end changes.** There is no build step — edit `web/app.js`, `web/js/*.js`, and `web/css/*.css` directly and reload. New JS modules go in `web/js/` and are loaded from `index.html` before `app.js`.
