# SpinUI — an agentic harness for building things

SpinUI is a local, self-hosted coding agent with an IDE around it. You describe what you want, the agent writes and runs the code in a sandboxed workspace, and you watch it happen in a file explorer, editor, terminal, and live preview — then keep working on the result yourself.

It runs entirely on your machine against whichever LLM provider you configure (DeepSeek, OpenAI, Anthropic, Gemini, Groq, or OpenRouter).

---

## Key features

- **Bring your own model** — switch between DeepSeek, OpenAI, Anthropic Claude, Gemini, Groq, and OpenRouter without changing anything else.
- **Real workspace, real tools** — the agent reads and writes files, greps, runs shell commands, fetches URLs, and searches the web.
- **Live preview and dev server** — SpinUI detects the project type and serves it, so you see the app as the agent builds it.
- **Plan before code** — the agent drafts an implementation plan you can edit, approve, or send back for revision.
- **Self-healing loop** — linters and compilers run on generated code and feed their errors back to the agent automatically.
- **Git-tracked changes** — every agent edit is committed to a local repo. Undo a chat turn to rewind conversation and files together, or open **File history** to restore the files to any earlier point on their own.
- **Approval gates** — file reads and writes run automatically; shell commands wait for your explicit approval.
- **Terminal UI** — the same agent in a full-screen terminal app: `spinui` in any folder.
- **Vision input** — paste screenshots and mockups into the chat for the agent to work from.

---

## Quick start

### 1. Install

```bash
git clone https://github.com/geekpascal/spinui-web.git
cd spinui-web
./install.sh            # or: make install
```

This builds `spinui` into `~/.local/bin` (set `PREFIX` to change it) and tells you if that folder still needs to go on your `PATH`. You need Go and git.

### 2. Add a model provider

```bash
spinui setup
```

Pick a provider and paste its API key. Keys are saved to `~/.config/spinui/.env` (readable only by you). DeepSeek, Anthropic, OpenAI, Gemini, Kimi, Groq and OpenRouter all work.

### 3. Use it

| Command | What it does |
| --- | --- |
| `spinui` | Chat with the agent about the **current folder** in a full-screen terminal UI |
| `spinui ~/code/app` | The same, for another folder |
| `spinui open .` | Open the current folder in the **browser IDE** (starts it if needed) |
| `spinui web` | Start the browser IDE at http://localhost:8080 |
| `spinui run "add a health check endpoint"` | Run one task here and exit (`--yes` lets it run shell commands) |
| `spinui help` | Everything else |

### The terminal UI

`spinui` streams the agent's replies as rendered markdown, shows each tool call as it happens (files read and edited with `+/−` line counts, commands and their output, commits), and keeps a running token and cost count in the status bar.

- Shell commands wait for you: **y** run, **e** edit first, **a** allow for the rest of the session, **n** skip.
- Plans wait for **y** (build it) or **n** (tell the agent what to change).
- Questions from the agent are answered inline — type an option's number or your own answer.
- Messages sent while the agent is busy are queued.
- `/model` switches provider or model, `/open` shows the folder in the browser IDE, `/auto` toggles running commands without asking, `/cost`, `/clear`, `/help`.
- Enter sends, Alt+Enter adds a line, ↑/↓ recall earlier prompts, Ctrl+C stops the task (again to quit).

### The browser IDE

`spinui open <folder>` (or **Open folder** on the start screen) works on code in place. **New project** creates an empty folder in SpinUI's workspace, and **Just describe it** names a project and hands the task straight to the agent.

### Developing SpinUI

```bash
cp .env.example .env    # keys for local development
go run . web            # browser IDE
go run .                # terminal UI on this repo
make check              # gofmt, vet, tests
```

---

## How it works

```
                     ┌──────────────────┐
                     │   Your task      │
                     └────────┬─────────┘
                              │
                              ▼
                     ┌──────────────────┐
                     │  SpinUI agent    │◄────────────────┐
                     └────────┬─────────┘                 │
                              │ (prompt + tool schemas)   │
                              ▼                           │
                     ┌──────────────────┐                 │ (tool calls,
                     │       LLM        │                 │  file writes,
                     └────────┬─────────┘                 │  shell commands)
                              │ (action)                  │
                              ▼                           │
                     ┌──────────────────┐                 │
                     │ Sandbox workspace│─────────────────┘
                     │ (git, linters,   │
                     │  dev server)     │
                     └──────────────────┘
```

1. **Isolation** — each session gets its own folder under the workspace data directory (`SPINUI_DATA_DIR`, default: your OS config dir; set it to `./generated` during development).
2. **Observation** — SpinUI watches what the agent writes and runs code-quality checks on it.
3. **Traceability** — everything lands in a git repo you can inspect, diff, and roll back.

Opened folders are the exception to isolation: they live wherever you pointed SpinUI, and the agent edits them in place.

---

## Supported providers

| Provider | Default model | Environment variable |
| --- | --- | --- |
| **DeepSeek** | `deepseek-chat` | `DEEPSEEK_API_KEY` |
| **OpenAI** | `gpt-5.6-terra` / `gpt-5.6-sol` | `OPENAI_API_KEY` |
| **Anthropic Claude** | `claude-sonnet-5` / `claude-opus-5` | `ANTHROPIC_API_KEY` |
| **Gemini** | `gemini-3.1-flash-lite` | `GEMINI_API_KEY` |
| **Groq** | `llama-3.3-70b-versatile` | `GROQ_API_KEY` |
| **OpenRouter** | `deepseek/deepseek-chat` | `OPENROUTER_API_KEY` |

---

## Security and safety

SpinUI runs code on your machine, so its defaults are conservative:

- **Local only.** The server listens on `127.0.0.1`/`[::1]` and only answers requests whose `Host` is localhost. Browser requests to its API must come from SpinUI's own page, so other websites — and the apps you preview, which run on their own ports — cannot drive it. Set `SPINUI_HOST` only if you understand that SpinUI has no login.
- **Commands ask first.** Shell commands wait for your approval in both the browser and the terminal unless you turn on auto-approve. Reads and edits inside the open project run automatically.
- **Scoped file access.** File tools stay inside the open project (symbolic links included), cannot write inside `.git`, and cannot delete the project itself or a folder you opened. Your home folder, anything above it, and the disk root cannot be opened at all.
- **Secrets stay out of child processes.** Commands, dev servers and the terminal run without your API keys and tokens (`*_API_KEY`, `*_TOKEN`, `*_SECRET`, …) in their environment.
- **Command checks are a safety net, not a sandbox.** SpinUI refuses obvious escapes (paths outside the workspace, `rm -rf .`, inline `node -e`/`python -c`, git settings that run programs), but an approved command can still do anything your user can. Read commands before approving them.

### Opening a folder

Opening a folder points the agent at code that lives outside the workspace, and it edits those files in place. Two things to know:

- SpinUI commits the folder's current contents before the agent's first change, so undo can never reach past the state you started from. If the folder isn't a git repo yet, it becomes one.
- Agent commits land on your current branch. They are ordinary commits — inspect them with `git log`, keep them, or drop them.

Undo is still destructive by design: it runs `git reset --hard` and `git clean -fd`, so uncommitted edits made *after* you opened the folder are discarded along with the agent's work. Point it at something you have backed up or under version control.

### Tests, rollback and clean-up are opt-in

After the agent changes files, SpinUI runs the project's test suite and shows the agent any failures. It does **not** reset your project when tests fail unless you set `SPINUI_AUTO_ROLLBACK=1` (and never in a folder you opened), and it does not delete old session workspaces unless you set `SPINUI_RETENTION_DAYS`.

---

## License

[MIT](LICENSE) © Dike Victor Pascal
