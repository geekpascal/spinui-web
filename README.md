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
- **MCP servers** — plug in GitHub, databases, browsers and hundreds more tools over the Model Context Protocol.
- **Skills** — teach the agent your team's way of doing things with `SKILL.md` folders it loads when a task matches.
- **Web search** — add a Tavily key in Settings and the agent can search the web.
- **Vision input** — paste screenshots and mockups into the chat for the agent to work from.

---

## Quick start

### 1. Install

```bash
curl -fsSL https://raw.githubusercontent.com/geekpascal/spinui-web/main/install.sh | sh
```

This downloads the latest release for your Mac or Linux machine (Intel or ARM), checks it against the SHA-256 published with the release, and puts `spinui` in `~/.local/bin`. Set `PREFIX` to install somewhere else. It tells you if that folder still needs to go on your `PATH`. Nothing else needs to be installed.

- **Building from source:** with no release for your platform, the installer builds from source instead, which needs Go and git. Set `SPINUI_FROM_SOURCE=1` to always build from source, or run `make install` in a checkout.
- **Windows:** download `spinui_windows_amd64.zip` from [Releases](https://github.com/geekpascal/spinui-web/releases).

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
| `spinui mcp …` | Add, list or remove MCP servers |
| `spinui skills …` | Add, list or remove skills |
| `spinui update` | Install the latest release (asks first) |
| `spinui help` | Everything else |

### Updates

- **Checking:** once a day, SpinUI asks GitHub whether a newer release exists. It remembers the answer and sends nothing about you.
- **Notices:** a new version shows up as a one-line notice in the terminal UI and as a small card in the browser IDE.
- **Nothing installs by itself.** To update:
  - run `spinui update`, which shows the new version and asks y/N
  - type `/update install` in the terminal UI
  - click **Update** in the IDE and confirm

  Each one downloads the release for your machine, checks it against the release's published SHA-256, runs it once, and swaps it in. Restart SpinUI afterwards.
- **Turning it off:** set `SPINUI_NO_UPDATE_CHECK=1`, or switch it off in Settings. `spinui update` still works when you ask.
- **Source builds:** a `spinui` built from source doesn't get notices, since its version isn't a release number. `spinui update` can still replace it with the latest release.
- **On v0.1.0?** It predates `spinui update`, so run the install line once to get it.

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

### Web search

Open **Settings** in the browser IDE, paste a [Tavily](https://tavily.com) key and click **Save key** — the agent can search the web right away, no restart. `spinui setup` offers the same. The key is stored only in `~/.config/spinui/.env` (readable by you alone) and is never sent back to the browser.

### MCP servers

[MCP](https://modelcontextprotocol.io) servers give the agent new tools. SpinUI reads `~/.config/spinui/mcp.json` in the same `{"mcpServers": {...}}` format Claude Desktop and Cursor use, so the snippet from a server's README pastes straight in:

```bash
spinui mcp add github --env GITHUB_PERSONAL_ACCESS_TOKEN=ghp_… -- npx -y @modelcontextprotocol/server-github
spinui mcp add docs --url https://example.com/mcp          # a remote (HTTP) server
spinui mcp add-json '{"mcpServers": {"time": {"command": "uvx", "args": ["mcp-server-time"]}}}'
spinui mcp list
```

Or use **Settings → MCP servers** in the browser IDE: paste the JSON, then switch servers on or off, mark them trusted, or remove them. In the terminal UI, `/mcp` shows what is connected.

- Servers start in the background; their tools appear to the agent as `mcp__<server>__<tool>` once they are ready.
- **The agent asks before every MCP tool call** — a card in the browser, a prompt in the terminal — unless you mark that server *trusted* (or turn on YOLO mode).
- Local servers run with SpinUI's environment minus your API keys and tokens, plus only the `env` you configure for them.

### Skills

A skill is a folder with a `SKILL.md`: a short front matter saying what it is for, then instructions (and any files they refer to) — the open [Agent Skills](https://agentskills.io) format:

```markdown
---
name: release-notes
description: Write release notes from the git history when asked to prepare a release.
---

1. Read `git log` since the last tag …
```

The agent sees only each skill's name and description, and loads the full instructions with its `use_skill` tool when a request matches — so installed skills cost almost nothing until they are used.

```bash
spinui skills add ~/my-skills/release-notes        # a folder
spinui skills add https://github.com/anthropics/skills   # every skill in a repository
spinui skills list
```

Installed skills (`~/.config/spinui/skills/`) work in every project; a project can keep its own in `.spinui/skills/`, which win on a name clash. **Settings → Skills** and `/skills` in the terminal UI list them. Installing only copies files — nothing in a skill runs until the agent decides to use it, and shell commands still ask first.

### Developing SpinUI

```bash
cp .env.example .env    # keys for local development
go run . web            # browser IDE
go run .                # terminal UI on this repo
make check              # gofmt, vet, tests
make dist               # release archives for every platform, into dist/
```

To publish a release, push a version tag:

```bash
git tag v0.2.0 && git push origin v0.2.0
```

The Release workflow then runs the tests, builds macOS, Linux and Windows archives with `scripts/build-release.sh`, and attaches them with a `checksums.txt` to a GitHub release. `install.sh` downloads from the latest release. Pull requests that change the installer or the release files run the same build without publishing.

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

| Provider | Models offered (default first) | Environment variable |
| --- | --- | --- |
| **DeepSeek** | `deepseek-flash`, `deepseek-v4-pro` | `DEEPSEEK_API_KEY` |
| **Anthropic Claude** | `claude-opus-5-5`, `claude-sonnet-5-5`, `claude-haiku-5-5`, `claude-fable-5-2` | `ANTHROPIC_API_KEY` |
| **OpenAI** | `gpt-6-sol`, `gpt-6-luna` | `OPENAI_API_KEY` |
| **Gemini** | `gemini-4-hydrogen`, `gemini-4-neon`, `gemini-4-carbon`, `gemini-3.5-flash-lite` | `GEMINI_API_KEY` |
| **Kimi (Moonshot)** | `kimi-k3.1-pro`, `kimi-k3.1-pro-highspeed` | `MOONSHOT_API_KEY` |
| **Groq** | `openai/gpt-oss-120b`, `openai/gpt-oss-20b` | `GROQ_API_KEY` |
| **OpenRouter** | `deepseek/deepseek-v4.1-flash` and other current slugs | `OPENROUTER_API_KEY` |
| **Local models** | whatever your Ollama or LM Studio has installed | none (see below) |

Any other model ID a provider serves still works when you set it yourself. A saved model that its provider has shut down, such as `deepseek-chat` or `gpt-4o`, moves to its replacement automatically.

OpenAI's GPT-6.1 and GPT-6.2 models aren't listed: they can't call tools through the Chat Completions API that SpinUI uses.

### Local models

SpinUI can run on models installed on your own computer, with no key and no cost.

- **Ollama** (`127.0.0.1:11434`) and **LM Studio** (`127.0.0.1:1234`) are found automatically, along with the models they have installed.
- For another OpenAI-compatible server, such as llama.cpp's server or vLLM, set `LOCAL_BASE_URL` to its `/v1` URL. Add `LOCAL_API_KEY` if that server needs a key.

To use one, pick **Local models** in `spinui setup`, choose it in the IDE's model menu, or run `/model local/<model>` in the terminal UI. With no API key set at all, `spinui` uses a running local model automatically.

What to expect:

- **Tools:** SpinUI's agent works by calling tools, so pick a model that supports them. Ollama and LM Studio report this, and models that can't are marked.
- **Context:** give the model at least 32K of context, because SpinUI's instructions and tool list are long. In Ollama, start it with `OLLAMA_CONTEXT_LENGTH=32768 ollama serve`. In LM Studio, set the context length when you load the model.
- **Speed and quality:** these depend on your hardware and the model. Small models often struggle with long multi-step tasks.
- **Privacy:** SpinUI only sends requests to a local server on this computer, unless you set `LOCAL_BASE_URL` yourself.

---

## Security and safety

SpinUI runs code on your machine, so its defaults are conservative:

- **Local only.** The server listens on `127.0.0.1`/`[::1]` and only answers requests whose `Host` is localhost. Browser requests to its API must come from SpinUI's own page, so other websites — and the apps you preview, which run on their own ports — cannot drive it. Set `SPINUI_HOST` only if you understand that SpinUI has no login.
- **Commands ask first.** Shell commands wait for your approval in both the browser and the terminal unless you turn on auto-approve. Reads and edits inside the open project run automatically.
- **Scoped file access.** File tools stay inside the open project (symbolic links included), cannot write inside `.git`, and cannot delete the project itself or a folder you opened. Your home folder, anything above it, and the disk root cannot be opened at all.
- **Secrets stay out of child processes.** Commands, dev servers and the terminal run without your API keys and tokens (`*_API_KEY`, `*_TOKEN`, `*_SECRET`, …) in their environment.
- **Command checks are a safety net, not a sandbox.** SpinUI refuses obvious escapes (paths outside the workspace, `rm -rf .`, inline `node -e`/`python -c`, git settings that run programs), but an approved command can still do anything your user can. Read commands before approving them.

### Opening a folder

Opening a folder points the agent at code that lives outside the workspace, and it edits those files in place. What happens to your git history:

- **Opening changes nothing.** No commit, no `git init`, no files touched — your branch, `git log` and `git status` stay as they were.
- **Your uncommitted work is snapshotted, not committed.** At the start of each agent turn SpinUI saves your working tree (edits, new files, deletions) under a hidden ref, `refs/spinui/baseline/…`. The agent's commits leave those changes out unless the agent edits the same file, so they stay yours and uncommitted.
- **Agent commits land on your current branch.** They are ordinary commits — inspect them with `git log`, keep them, or drop them. (A folder that isn't a git repo becomes one at the agent's first turn.)
- **Undoing a chat turn** resets to the commit before the agent's first change and puts your uncommitted work from the start of that turn back, exactly as it was. Anything on disk right before the undo is saved under `refs/spinui/safety/…` first, so an undo is recoverable too (`git for-each-ref refs/spinui` lists them; `git checkout <snapshot> -- <file>` brings a file back).
- **Restoring from File history** works the same way. What's on disk, including uncommitted work, and the commits the restore drops are saved under `refs/spinui/safety/…` first. Nothing is committed on your branch.

### Tests, rollback and clean-up are opt-in

After the agent changes files, SpinUI runs the project's test suite and shows the agent any failures. It does **not** reset your project when tests fail unless you set `SPINUI_AUTO_ROLLBACK=1` (and never in a folder you opened), and it does not delete old session workspaces unless you set `SPINUI_RETENTION_DAYS`.

---

## License

[MIT](LICENSE) © Dike Victor Pascal
