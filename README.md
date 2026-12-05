<p align="center">
  <img src="internal/server/web/images/spinui_logo.svg" width="84" alt="">
</p>

<h1 align="center">SpinUI</h1>

<p align="center">
  <b>The open-source agentic harness for spinning up great UI.</b><br>
  Describe the app or page you want. SpinUI plans it, designs it, writes the code, runs it and shows you the result,<br>
  in your terminal or your browser.<br>
  Use Claude, GPT, Gemini, DeepSeek or Kimi, or a free model running on your own computer.
</p>

<p align="center">
  <a href="https://github.com/geekpascal/spinui-web/releases/latest"><img src="https://img.shields.io/github/v/release/geekpascal/spinui-web?label=release&color=7c6cff" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-2ea44f" alt="MIT licence"></a>
  <img src="https://img.shields.io/badge/runs%20on-macOS%20%C2%B7%20Linux%20%C2%B7%20Windows-555" alt="Runs on macOS, Linux and Windows">
  <img src="https://img.shields.io/badge/built%20with-Go-00ADD8" alt="Built with Go">
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#why-spinui">Why SpinUI</a> ·
  <a href="#features">Features</a> ·
  <a href="#supported-providers">Models</a> ·
  <a href="#security-and-safety">Security</a>
</p>

<p align="center">
  <img src="docs/images/ide.gif" width="100%" alt="An animation of the SpinUI browser IDE. spinui open . is typed in a terminal and the folder opens in the browser. A brief for a trip planner's landing page is typed into the chat; the agent's plan opens for review and is approved; it writes styles.css, app.js and index.html, and the live preview shows the page. SpinUI then checks the page in a browser at desktop and phone size, finds three links that go nowhere, the agent fixes index.html and styles.css, a second check finds no problems, and the work is committed.">
</p>

<p align="center"><sub><code>spinui open .</code> opens a folder in the browser IDE. Here the agent plans a landing page, waits for the plan to be approved, builds it in the live preview, checks it in a browser, fixes the links that went nowhere and commits.</sub></p>

## Install

**macOS and Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/geekpascal/spinui-web/main/install.sh | sh
```

**Windows** (PowerShell)

```powershell
irm https://raw.githubusercontent.com/geekpascal/spinui-web/main/install.ps1 | iex
```

<p align="center">
  <img src="docs/images/install.png" width="80%" alt="The SpinUI installer in a terminal: it finds the latest release for the machine, downloads it, verifies its SHA-256, installs it, and draws the SpinUI wordmark">
</p>

Either line downloads one small program, checks it against the SHA-256 published with the release, and puts it on your `PATH`. You don't need Go, Node or Docker. Then:

```bash
spinui setup      # add an API key, or pick a local model
spinui            # chat with the agent about the folder you're in
spinui open .     # or work on it in the browser IDE
```

## Why SpinUI

- **Use the model you want.** Pick Claude, GPT, Gemini, DeepSeek, Kimi, Groq or OpenRouter, or run a model on your own computer with Ollama or LM Studio, free and private. Switch whenever you like.
- **Terminal or browser, same agent.** Stay in a full-screen terminal app, or open the browser IDE with a file explorer, editor, terminal and live preview of what the agent builds.
- **You stay in control.** Shell commands wait for your OK, every change can be undone, the agent never commits to your own repository, and your API keys stay on your machine and out of the commands the agent runs.
- **It checks its own work.** Linters, compilers and your tests run after each change. Pages it builds are opened in a real browser at desktop and phone size, and the agent fixes what it finds before it says it's done.
- **Make it yours.** Add tools from any MCP server, teach it your team's conventions with skills, and let it search the web.
- **Open source, one program.** SpinUI is MIT-licensed, ships as a single binary, runs entirely on your machine, and tells you when an update is out.

<p align="center">
  <img src="docs/images/terminal.gif" width="88%" alt="An animation of SpinUI's terminal UI. spinui is typed in a project folder, the SpinUI mark assembles from dots, turns and settles on the welcome screen, and a task is typed: add a light theme with a toggle in the nav. Each step shows as it happens: reading and searching the styles, then editing styles.css, index.html and app.js with the added lines. A shell command waits under Run this command? until y is pressed, then its output, a summary, a check of the page in a browser on desktop and phone with no problems, the commit and the three files changed.">
</p>

<p align="center"><sub><code>spinui</code> in any folder starts the terminal UI. Here it adds a light theme, asks before running a command, checks the page in a browser and commits.</sub></p>

## Features

- **Bring your own model**: DeepSeek, Anthropic Claude, OpenAI, Gemini, Kimi, Groq, OpenRouter, or local models through Ollama, LM Studio or any OpenAI-compatible server.
- **Real workspace, real tools**: the agent reads and writes files, greps, runs shell commands, fetches URLs, and searches the web.
- **Live preview and dev server**: SpinUI detects the project type and serves it, so you see the app as the agent builds it.
- **Plan before code**: the agent drafts an implementation plan you can edit, approve, or send back for revision.
- **Self-healing loop**: linters and compilers run on generated code and feed their errors back to the agent automatically.
- **Page checks**: when the agent changes a page, SpinUI opens it in a headless browser at desktop and phone size, and again in dark mode if the page has one. It hands the agent what it finds, with screenshots: errors, failed requests, broken images, links that go nowhere, overflow, overlapping or clipped content, low contrast, small text and small tap targets. Colour and size problems name the fix and where it goes, such as `styles.css:59 (.more h2)`. The agent can also check the other pages a page links to, or click and type on a page before it's checked.
- **Project Brain**: each project's `.spinui/` folder holds what the agent knows about it: context, research, design, icons, architecture, practices, deliverables and notes, plus the project's own skills. The agent reads a digest of it with every task and keeps it up to date, and the IDE's **Brain** panel shows it. SpinUI adds `.spinui/` to the project's `.gitignore`.
- **Git that knows whose repo it is**: in a project SpinUI creates, each task becomes one commit. In a repository you open, nothing is committed for you: the changes wait in `git status` for you to review. Either way, undo a chat turn to rewind conversation and files together, or open **File history** to restore the files to any earlier commit on their own.
- **Approval gates**: file reads and writes run automatically; shell commands wait for your explicit approval.
- **Terminal UI**: the same agent in a full-screen terminal app, with `spinui` in any folder.
- **MCP servers**: plug in GitHub, databases, browsers and hundreds more tools over the Model Context Protocol.
- **Skills**: teach the agent your team's way of doing things with `SKILL.md` folders it loads when a task matches.
- **Web search**: add a Tavily key in Settings and the agent can search the web.
- **Vision input**: paste screenshots and mockups into the chat for the agent to work from.
- **Updates**: SpinUI mentions new releases and installs one only when you ask.

---

## Getting started

### 1. Install

The [install lines above](#install) fetch the latest release for your machine: macOS or Linux (Intel or ARM), or Windows (x64 or ARM).

- **macOS and Linux:** `spinui` goes in `~/.local/bin`; set `PREFIX` to install somewhere else. The installer tells you if that folder still needs to go on your `PATH`.
- **What you see:** in a terminal, the installers show each step live, with a progress bar for the download; in a log they print plain lines. Set `NO_COLOR=1` for no colour.
- **Network trouble:** a download that stalls for a minute stops with a message saying so, rather than hanging.
- **Windows:** `spinui.exe` goes in `%LOCALAPPDATA%\Programs\SpinUI`, which is added to your user `PATH`, with no admin rights needed. Set `SPINUI_INSTALL_DIR` to install somewhere else, and open a new terminal afterwards.
- **Building from source:** where there's no release for your platform, `install.sh` builds from source instead, which needs Go and git. Set `SPINUI_FROM_SOURCE=1` to always build from source, or run `make install` in a checkout.

### 2. Add a model provider

```bash
spinui setup
```

Pick a provider and paste its API key, or choose **Local models** to use one running on your computer. Keys are saved to `~/.config/spinui/.env`, readable only by you. DeepSeek, Anthropic, OpenAI, Gemini, Kimi, Groq and OpenRouter all work.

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

  Each one downloads the release for your machine, checks it against the release's published SHA-256, runs it once, and swaps it in.
- **Switching to it:** whatever is running keeps the old version until it restarts, and SpinUI does that for you on one click.
  - **Browser IDE:** it shows **Restart now**. It restarts in place, on the same port, and the page reloads itself.
  - **Terminal UI:** type `/restart`. It comes back on the new version with your conversation.
  - **`spinui update`:** offers to restart a browser IDE that's running.
  - Restarts never happen on their own or while an agent is working.
- **Turning it off:** set `SPINUI_NO_UPDATE_CHECK=1`, or switch it off in Settings. `spinui update` still works when you ask.
- **Source builds:** a `spinui` built from source doesn't get notices. `spinui update` offers the latest release only when it's newer than the release the build started from. A build of `v0.2.1` plus a few commits is never "updated" back to `v0.2.1`.
- **Windows:** a running `spinui.exe` can't be overwritten, so the update moves it aside and SpinUI deletes it the next time it starts.
- **On v0.1.0?** It predates `spinui update`, so run the install line once to get it.

### The terminal UI

`spinui` streams the agent's replies as rendered markdown, shows each tool call as it happens (files read and edited with `+/−` line counts, commands and their output, commits), and keeps a running token and cost count in the status bar.

- **The intro:** on start, the SpinUI mark assembles from dots, turns and settles on the welcome screen, in about four seconds. Any key skips it and still types. It doesn't play over SSH, in CI, with `NO_COLOR` set, or when the output isn't a terminal. Set `SPINUI_NO_ANIMATION=1` to turn it off.

- Shell commands wait for you: **y** run, **e** edit first, **a** allow for the rest of the session, **n** skip.
- Plans wait for **y** (build it) or **n** (tell the agent what to change).
- Questions from the agent are answered inline — type an option's number or your own answer.
- **Esc** (or Ctrl+C) stops the task, including any command it is running and everything that command started.
- Messages sent while the agent is busy wait above the box and go in order. ↑ on an empty box takes the last one back to edit; stopping the task puts them all back in the box instead of sending them.
- `/model` switches provider or model, `/open` shows the folder in the browser IDE, `/auto` toggles running commands without asking, `/cost`, `/clear`, `/help`.
- **Enter** sends. **Shift+Enter** adds a line in terminals that report it (iTerm2, Ghostty, WezTerm, kitty, xterm). In any terminal, so do **Ctrl+J** and typing `\` then Enter. The box grows as a message wraps.
- **Images:** drag an image file into the terminal, or copy one and press **Ctrl+V**. It shows as `[Image #1]` and goes with the message, for models that can see images.
- ↑/↓ recall earlier prompts. Ctrl+C clears the box, and pressed twice, quits.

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

Or just ask the agent, in either UI, for example "add the GitHub MCP server" with a link to its README. It reads the page, adds the server, and tells you whether it started.
- **Approval:** every change waits for your yes, on a card that shows exactly what will run, with tokens masked.
- **Trust:** servers added this way are never trusted. Trusting one stays your call.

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

The agent can do the same when you ask it to install or remove a skill. Each change waits for your yes.

Installed skills (`~/.config/spinui/skills/`) work in every project; a project can keep its own in `.spinui/skills/`, which win on a name clash. `spinui skills add --project …` installs one there, and the agent can write project skills too, such as a playbook for adding a page the way this project does it. **Settings → Skills** and `/skills` in the terminal UI list them. Installing only copies files — nothing in a skill runs until the agent decides to use it, and shell commands still ask first.

### Developing SpinUI

```bash
cp .env.example .env    # keys for local development (a key saved with `spinui setup` wins)
go run . web            # browser IDE
go run .                # terminal UI on this repo
make check              # gofmt, vet, tests
make dist               # release archives for every platform, into dist/
```

To publish a release, push a version tag:

```bash
git tag v0.2.0 && git push origin v0.2.0
```

The Release workflow then:

1. runs the tests
2. builds macOS, Linux and Windows archives with `scripts/build-release.sh`
3. installs one with `install.sh` under `dash`, both into a log and in a terminal
4. on a Windows runner, installs them with `install.ps1`, starts `spinui.exe`, reinstalls over a running copy, and checks that a tampered archive is refused and that a missing release or a network failure is reported
5. attaches the archives and a `checksums.txt` to a GitHub release

`install.sh` and `install.ps1` download from the latest release. Pull requests that change the installers, the updater or the release files run the same checks without publishing.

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
- **Context:** with Ollama, SpinUI runs the model with 32K of context (or less, if the model was built for less), so nothing needs setting. `SPINUI_LOCAL_CONTEXT` changes it. In LM Studio, load the model with at least 16K of context.
- **Small models:** local models get a short prompt written for them, only the file, search and shell tools, and help with the mistakes small models make:
  - tool calls written as JSON text are run, not shown
  - a call repeated over and over is stopped
  - a write that would wipe most of a file is refused
  - `npm install` in a folder with no package.json is refused
  - when only repeats of saved work are coming back, the run ends
  - `SPINUI_LOCAL_FULL=1` gives a large local model the full prompt and every tool
  - `SPINUI_LOCAL_TEMPERATURE` changes the sampling temperature (0.2 by default; `default` keeps the model's own)
- **Speed and quality:** these depend on your hardware and the model. A 3B model builds a simple three-file website; bigger models do more.
- **Privacy:** SpinUI only sends requests to a local server on this computer, unless you set `LOCAL_BASE_URL` yourself.

---

## Security and safety

SpinUI runs code on your machine, so its defaults are conservative:

- **Local only.** The server listens on `127.0.0.1`/`[::1]` and only answers requests whose `Host` is localhost. Browser requests to its API must come from SpinUI's own page, so other websites — and the apps you preview, which run on their own ports — cannot drive it. Set `SPINUI_HOST` only if you understand that SpinUI has no login.
- **Commands ask first.** Shell commands wait for your approval in both the browser and the terminal unless you turn on auto-approve (`/auto`). A short list of read-only ones (`ls`, `cat`, `grep`, `git status`/`diff`/`log`, …) runs without asking, limited to flags that can't write a file or start another program; set `SPINUI_PROMPT_READONLY=1` to be asked for those too. Reads and edits inside the open project run automatically.
- **Scoped file access.** File tools stay inside the open project (symbolic links included), cannot write inside `.git`, and cannot delete the project itself or a folder you opened. Your home folder, anything above it, and the disk root cannot be opened at all.
- **Files elsewhere, one at a time.** Ask the agent to use a file outside the project ("use ~/Downloads/hero.jpg as the hero background", "fill the menu from ~/Desktop/menu.pdf") and it copies it in (`import_file`), reads its text, PDF included (`read_external_file`), or looks at an image (`view_image`, when the model can see images; images inside the project need no approval). Every outside path asks for your approval, even with auto-approve on, and private places are always refused: `~/.ssh`, keychains, cloud credentials, browser and mail data, `.env` files and SpinUI's own settings.
- **Secrets stay out of child processes.** Commands, dev servers and the terminal run without your API keys and tokens (`*_API_KEY`, `*_TOKEN`, `*_SECRET`, …) in their environment.
- **Command checks are a safety net, not a sandbox.** SpinUI reads each command before it runs. Everyday shell (pipes, loops, `if`, `$( … )`, common tools) just works. A command it can't vouch for (a path outside the workspace, inline `node -e`/`python -c`, a program it doesn't know, git settings that run programs) asks for your approval, even with auto-approve on, and runs once you allow it. `sudo`, shutting the computer down, formatting a disk and `rm -rf` of the project, its parent or your home folder are always refused. An approved command can still do anything your user can, so read commands before approving them. Commands you type into the IDE's terminal yourself only go through the refused list.

### Opening a folder

Opening a folder points the agent at code that lives outside the workspace, and it edits those files in place. What happens to your git history:

- **Opening changes nothing.** No commit, no `git init`, no files touched — your branch, `git log` and `git status` stay as they were.
- **The agent doesn't commit to your repository.** Its changes wait in `git status`, next to yours, for you to review and commit. Ask it to commit and it commits just that work's files, with one message, and pushes only if you ask. (A folder that isn't a git repo becomes SpinUI's at the agent's first turn, and gets one commit per task like a project SpinUI made.)
- **`.spinui/` goes into your `.gitignore`.** That's where the agent keeps its plan and notes for the project; the line is added the first time the folder is created.
- **Packages and secrets are never picked up.** Whatever SpinUI commits leaves out `node_modules`, virtual environments, `__pycache__`, `.env` files (not `.env.example`) and `*.pem` keys, even where your `.gitignore` doesn't list them. Its hidden snapshots leave out the packages too, but keep a `.env` (locally, never pushed) so undo can bring it back. Your own git and ignore files aren't changed for this.
- **Your work is snapshotted, not committed.** At the start and end of each agent turn SpinUI saves your working tree (edits, new files, deletions) under hidden refs, `refs/spinui/baseline/…` and `refs/spinui/turn-end/…`.
- **Undoing a chat turn** puts back exactly the files that turn changed: its edits reverted, files it deleted back, files it created removed. Your branch, history and staged changes don't move, and files you changed since are left as they are. Anything on disk right before the undo is saved under `refs/spinui/safety/…` first, so an undo is recoverable too (`git for-each-ref refs/spinui` lists them; `git checkout <snapshot> -- <file>` brings a file back).
- **Restoring from File history** works the same way. What's on disk, including uncommitted work, and the commits the restore drops are saved under `refs/spinui/safety/…` first. Nothing is committed on your branch.

### Tests, rollback and clean-up are opt-in

After the agent changes files, SpinUI runs the project's test suite and shows the agent any failures. It does **not** reset your project when tests fail unless you set `SPINUI_AUTO_ROLLBACK=1` (and never in a folder you opened), and it does not delete old session workspaces unless you set `SPINUI_RETENTION_DAYS`.

---

## License

[MIT](LICENSE) © Dike Victor Pascal
