<p align="center">
  <img src="internal/server/web/images/spinui_logo.svg" width="84" alt="">
</p>

<h1 align="center">SpinUI</h1>

<p align="center">
  <b>The open-source agentic harness for spinning up great UI.</b><br>
  A coding agent with a full IDE in your browser and a terminal UI, in one program.<br>
  It plans with diagrams and live mockups, builds, checks its work in a real browser,<br>
  and runs agents side by side. Use any model, even a free one on your computer.
</p>

<p align="center">
  <a href="https://github.com/geekpascal/spinui-web/releases/latest"><img src="https://img.shields.io/github/v/release/geekpascal/spinui-web?label=release&color=7c6cff" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-2ea44f" alt="MIT licence"></a>
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#what-spinui-does">What it does</a> ·
  <a href="#usage">Usage</a> ·
  <a href="#models">Models</a> ·
  <a href="#security">Security</a>
</p>

<p align="center">
  <img src="docs/images/ide.gif" width="100%" alt="An animation of the SpinUI browser IDE. A brief for a landing page is typed into the chat. The agent looks at landing-page references, and its plan opens in the Plan tab with research, a palette, a diagram and a live mockup. The plan is approved, its steps tick off as the files are written, and the page shows in the live preview. A check in a browser finds three links that go nowhere; the agent fixes them, a second check finds no problems, and the work is committed.">
</p>

<p align="center"><sub><code>spinui open .</code> opens a folder in the browser IDE. The agent plans a landing page in the Plan tab, builds it once you approve, checks it in a browser, fixes what the check found and commits.</sub></p>

## Install

<p><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/os/apple-white.svg"><img src="docs/images/os/apple.svg" width="16" height="16" alt=""></picture>&nbsp; <b>macOS and Linux</b></p>

```bash
curl -fsSL https://raw.githubusercontent.com/geekpascal/spinui-web/main/install.sh | sh
```

<p><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/os/windows-white.svg"><img src="docs/images/os/windows.svg" width="16" height="16" alt=""></picture>&nbsp; <b>Windows</b> (PowerShell)</p>

```powershell
irm https://raw.githubusercontent.com/geekpascal/spinui-web/main/install.ps1 | iex
```

<p align="center">
  <img src="docs/images/install.png" width="80%" alt="The SpinUI installer in a terminal: it finds the latest release, downloads it, verifies its SHA-256 and installs it">
</p>

Each line downloads one program, checks it against the release's SHA-256 and puts it on your `PATH`. You don't need Go, Node or Docker. Then:

```bash
spinui setup      # add an API key, or pick a local model
spinui            # chat with the agent about the folder you're in
spinui open .     # or work on it in the browser IDE
```

- **Where it goes:** `~/.local/bin` on macOS and Linux (set `PREFIX` to change it), and `%LOCALAPPDATA%\Programs\SpinUI` on Windows, added to your `PATH` without admin rights (set `SPINUI_INSTALL_DIR` to change it).
- **No release for your platform?** `install.sh` builds from source, which needs Go and git. Or run `make install` in a checkout.

## What SpinUI does

SpinUI does what you expect from a coding agent: it reads your code, edits it, and runs commands and tests. Around that agent it gives you a complete workspace, and it adds what most agents skip: a design you agree on before it builds, and a look at the result before it says it's done. It never commits to your repository unless you ask, and every turn can be undone. SpinUI is a single Go binary, MIT-licensed, with nothing else to install and no account.

### A full IDE in your browser, and a terminal UI

`spinui open .` opens a folder in a browser IDE built around the agent:

- **Editor:** CodeMirror, with autosave, a diff view, quick open (**Cmd/Ctrl+P**) and a command palette.
- **Terminal:** a real shell, next to the agent.
- **Live preview:** your project served at desktop, tablet and phone widths. **Pick** an element on the page to show the agent exactly what you mean. The page's errors land in **Problems**, and **Fix with agent** hands them over.
- **Source Control:** stage, commit and switch branches, open pull requests, follow their checks and reviews, and merge. Clone a repository from GitHub, or publish a project to it.
- **Plan, Brain and Usage:** the agent's plan as a page, its memory of the project, and each model's tokens and cache use.

`spinui` in any folder starts the same agent in a full-screen terminal UI. Replies stream as rendered markdown, each edit shows the lines it added and removed, commands wait for your **y**, and `spinui --resume` brings back the folder's last chat. In both, you can paste a screenshot or a mockup into the chat for the agent to work from. In the browser IDE, click a pasted image to draw on it (a pen, an arrow or a box) and point the agent at what you mean.

<p align="center">
  <img src="docs/images/terminal.gif" width="88%" alt="An animation of SpinUI's terminal UI. A task is typed: add a light theme with a toggle in the nav. The agent reads the styles and edits styles.css, index.html and app.js, a shell command waits until y is pressed, the page is checked in a browser with no problems, and the work is committed.">
</p>

<p align="center"><sub><code>spinui</code> in any folder starts the terminal UI. Here it adds a light theme, asks before running a command, checks the page and commits.</sub></p>

### Plans you see and approve before any code

Before a bigger change, the agent writes a plan shaped to the task, the way a developer writes a design doc. A bug fix gets the cause and the fix, a feature gets the approach with a diagram, and a new screen gets research, a design direction and mockups.

The plan opens as a page, in the IDE's **Plan** tab or from a link in the terminal:

- Mermaid diagrams, drawn
- HTML mockups running live in desktop, tablet and phone frames
- the palette as swatches with contrast grades
- steps in phases that you can tick, edit and reorder

Edit anything, then press **Approve & build** or **Request changes**. Nothing is edited until you approve. In the terminal, the plan is drawn as a card with true-colour swatches and box-art flowcharts.

### It checks its own work

After each change, linters, compilers and your tests run, and their errors go straight back to the agent.

When the agent changes a page, SpinUI also opens it in a headless browser at desktop and phone size, and in dark mode if the page has one. It tells the agent what's wrong: console errors, failed requests, broken images, links that go nowhere, overflow, cut-off or overlapping text, low contrast and small tap targets. Colour and size problems come with the exact fix:

```text
Text has too little contrast: #a0a0a0 on #ffffff is 2.6:1, below the 4.5:1 that text this
size needs. Fix: in styles.css:8 (.more h2), change color: #a0a0a0 to color: #757575 (4.6:1 on #ffffff)
```

The agent fixes what it finds and checks again before it says it's done.

### Agents side by side, each on its own branch

- **Tasks in worktrees:** start a task from Source Control and the agent works in a branch and folder of its own, leaving your checkout alone.
- **Several at once:** each tab runs its own agent and shows whether it's working, needs you, or is done.
- **Review and land:** go through a task's changes hunk by hunk, undo what you don't want, then squash it onto its branch as one commit or open a pull request.

### It remembers your project

Each project keeps a **Project Brain** in `.spinui/`: its context, architecture and notes, its design DNA (palette, type, components), and an inventory of every image, icon, font and video with where each is used. The agent reads it with every task, so the tenth page matches the first. It also follows your project's rules in `AGENTS.md`, `CLAUDE.md` or `.spinui/rules.md`.

### Designs from real websites, not from memory

Agents that design from memory make pages that look alike. SpinUI's agent can start from real sites:

- **References:** 57 sites known for 12 kinds of screen, such as landing pages, pricing, dashboards, sign-in, shops and docs, each with a note on what to study there.
- **Measured, not guessed:** `look_at_site` opens a site at desktop and phone size and reads its real fonts, colours, corner radius, shadows and CSS variables. Point it at one part, such as the nav or a pricing card, and it returns that part's layout, contents and hover state.

Ask for "a pricing page like Linear's" and the plan is built from linear.app/pricing's real numbers. The agent takes values and layout ideas, never a site's logo, images or copy, and your project's own design comes first.

### Exact copies of a website

Ask SpinUI to "clone https://example.com" and `clone_site` copies the site's real files instead of redrawing it:

- **Everything the page uses:** it opens the site in a browser at desktop and phone size and scrolls through it, so it also keeps the code, images and data that only load as you scroll or click. It also downloads the files that this code names, such as fonts in stylesheets, code loaded later, and images in hidden parts of the page.
- **Works offline:** images and fonts from other hosts, such as a CMS or a font service, are copied too, and the links to them are rewritten. Analytics and tracking scripts are left out.
- **Checked against the original:** it serves the copy and compares it with the live site, screen by screen at desktop and phone size, then lists anything that is missing.
- **Step by step:** it takes a minute or two, and the chat shows each step as it happens, with the files it has so far. Taking a design shows its steps too.

The copy is the site's built output, so you serve its folder to view it. The site's logo, images and text still belong to its owner.

### A website's look for your own project

Ask SpinUI to "give my app the look and feel of https://example.com" and it brings that site's design into your project, in your project's own framework, with your content:

- **A design kit from the real site:** `take_design` reads the site in a browser and saves a kit in `.spinui/reference/`. The kit holds:
  - its font files
  - its colour and spacing variables for light and dark
  - its type and keyframes
  - the timing of what moves as the page loads, scrolls and follows the pointer, and what changes on hover
  - its icons and drawings as SVG files, and the icon set they come from when the page names it
  - how it shows pictures: size, crop, corners, frames, tilt and filters
  - the details that set it apart, such as grain, tilted stickers or a hand-drawn underline
  - every section's layout and styles, with a picture of each
- **Ported, not replaced:** the agent keeps your stack. In Next.js the fonts load with `next/font/local`, the tokens go into your Tailwind theme or CSS variables, and Django or Flask templates stay templates. Your words and images stay. Icons, pictures and drawings come over in the same style, made for your project; the site's own logo, photos and text come over only if you ask.
- **Checked side by side:** `compare_design` opens the site and your page together at desktop and phone size, section by section. It compares the fonts the browser really drew with, type, colours, spacing, buttons, motion, icons, pictures, drawings and hover effects, and names the sections nobody checked. The agent fixes what differs. If one of the site's colours fails a contrast check, it tells you rather than changing it.

The site's fonts may need a licence before you publish with them.

### Any model, even a small free one on your computer

Claude, GPT, Gemini, DeepSeek, Kimi, Groq and OpenRouter work, and so do Ollama and LM Studio models on your own computer, free and private. Small local models get a prompt written for them and guardrails for their usual mistakes; a 3B model can build a simple three-file website. Prompts are kept cacheable, and the **Usage** panel shows how much of each model's input the cache served.

### Yours to extend

Give the agent new tools with MCP servers, teach it your team's way of working with skills, and let it search the web. See [Extending the agent](#extending-the-agent).

## Usage

| Command | What it does |
| --- | --- |
| `spinui` | Chat with the agent about the current folder in the terminal UI |
| `spinui ~/code/app` | The same, for another folder |
| `spinui open .` | Open the current folder in the browser IDE |
| `spinui web` | Start the browser IDE at http://localhost:8080 |
| `spinui run "add a health check endpoint"` | Run one task and exit (`--yes` lets it run shell commands) |
| `spinui mcp …` / `spinui skills …` | Add, list or remove MCP servers or skills |
| `spinui update` | Install the latest release (asks first) |
| `spinui help` | Everything else |

### In the terminal UI

- Shell commands wait for you: **y** run, **e** edit first, **a** allow for the rest of the session, **n** skip. Plans wait for **y** or **n**.
- **Esc** stops the task and any command it started.
- **Enter** sends, and **Shift+Enter** or **Ctrl+J** adds a line. Messages you send while the agent works wait in a queue.
- Drag in an image file, or copy one and press **Ctrl+V**, to send it with your message.
- `/model` switches model, `/open` shows the folder in the browser IDE (starting it if needed), `/auto` runs commands without asking, and `/help` lists the rest.

### Updates

SpinUI updates itself. Every hour it checks for a new release and installs it in the background, after checking the download's SHA-256. It never restarts on its own: the terminal UI shows `✔ Update installed · /restart to apply`, and the IDE offers **Restart now**. Your conversation comes with you.

To install by hand, run `spinui update` or type `/update install`. Set `SPINUI_NO_AUTO_UPDATE=1` to only be told about new releases, or `SPINUI_NO_UPDATE_CHECK=1` (or the switch in the IDE's Settings) to turn checking off. Builds from source never replace themselves.

## Extending the agent

### MCP servers

[MCP](https://modelcontextprotocol.io) servers give the agent new tools. SpinUI reads `~/.config/spinui/mcp.json`, in the same format as Claude Desktop and Cursor, so a server's README snippet pastes straight in:

```bash
spinui mcp add github --env GITHUB_PERSONAL_ACCESS_TOKEN=ghp_… -- npx -y @modelcontextprotocol/server-github
spinui mcp add docs --url https://example.com/mcp      # a remote server
spinui mcp list
```

You can also paste the JSON into **Settings → MCP servers**, or ask the agent to add a server. The agent asks before every MCP tool call unless you mark the server trusted or turn on auto-approve (YOLO mode in the browser IDE, which starts on), and local servers never get your API keys.

A server with dozens of tools doesn't slow down every request: its tools load when a task needs them, or as soon as your message names the server.

### Skills

A skill is a folder with a `SKILL.md`, in the open [Agent Skills](https://agentskills.io) format: a name and a description, then instructions. The agent loads a skill only when a request matches it, so installed skills cost almost nothing until they're used.

```bash
spinui skills add ~/my-skills/release-notes
spinui skills add https://github.com/anthropics/skills   # every skill in a repository
spinui skills list
```

Skills in `~/.config/spinui/skills/` work in every project. A project's own skills go in `.spinui/skills/` and win on a name clash.

### Web search

Paste a [Tavily](https://tavily.com) key in **Settings**, or add it with `spinui setup`, and the agent can search the web.

## Models

| Provider | Models offered (default first) | Environment variable |
| --- | --- | --- |
| **DeepSeek** | `deepseek-flash`, `deepseek-v4-pro` | `DEEPSEEK_API_KEY` |
| **Anthropic Claude** | `claude-opus-5-5`, `claude-opus-5-6`, `claude-sonnet-5-5`, `claude-sonnet-5-6`, `claude-haiku-5-5`, `claude-fable-5-2` | `ANTHROPIC_API_KEY` |
| **OpenAI** | `gpt-6-sol`, `gpt-6.3-astra`, `gpt-6.2-sol`, `gpt-6.1-terra`, `gpt-6-luna` | `OPENAI_API_KEY` |
| **Gemini** | `gemini-4-hydrogen`, `gemini-helium`, `gemini-4-neon`, `gemini-4-carbon`, `gemini-3.5-flash-lite` | `GEMINI_API_KEY` |
| **Kimi (Moonshot)** | `kimi-k3.1-pro`, `kimi-k3.1-pro-highspeed` | `MOONSHOT_API_KEY` |
| **Groq** | `openai/gpt-oss-120b`, `openai/gpt-oss-20b` | `GROQ_API_KEY` |
| **OpenRouter** | `deepseek/deepseek-v4.1-flash` and other current slugs | `OPENROUTER_API_KEY` |
| **Local models** | whatever your Ollama or LM Studio has installed | none |

`spinui setup` saves keys to `~/.config/spinui/.env`, readable only by you. Any other model ID a provider serves works when you set it yourself. Claude Opus 5.6 needs Anthropic's standard 30-day data retention: an organization on zero data retention gets an error unless Anthropic has approved it.

### Local models

Ollama and LM Studio are found automatically, with the models they have installed. For another OpenAI-compatible server, such as llama.cpp or vLLM, set `LOCAL_BASE_URL` to its `/v1` URL, and `LOCAL_API_KEY` if it needs one. Pick **Local models** in `spinui setup`, choose one in the IDE's model menu, or run `/model local/<model>`. With no API key set, `spinui` uses a running local model.

- **Pick a model that supports tools.** Models that can't call tools are marked.
- **Context:** SpinUI runs Ollama models with 32K of context (`SPINUI_LOCAL_CONTEXT` changes it). In LM Studio, load the model with at least 16K.
- **Small models** get a short prompt and only the file, search and shell tools. `SPINUI_LOCAL_FULL=1` gives a large local model the full prompt and every tool.
- **Privacy:** requests go only to the local server, unless you set `LOCAL_BASE_URL` yourself.

## Security

SpinUI runs code on your machine, so its defaults are careful:

- **Local only.** The server listens on `127.0.0.1` and answers only its own page, so other websites and the apps you preview can't drive it. It has no login, so set `SPINUI_HOST` only if you understand that.
- **Commands ask first in the terminal,** unless you turn on auto-approve (`/auto`). The browser IDE starts in YOLO mode, so commands and MCP tools run there without asking; switch YOLO mode off in **Settings → General** and they ask first there too. A few read-only commands, such as `ls`, `cat` and `git status`, never ask. With auto-approve or YOLO mode on, every command runs without asking, as in Claude Code's bypass mode, but `sudo`, formatting a disk and `rm -rf` of the project or your home folder are always refused. These checks are a safety net, not a sandbox, so read a command before you approve it.
- **Files stay in the project.** File tools can't leave the open project or write inside `.git`. A file from elsewhere is copied in or read only after you approve it, and private places such as `~/.ssh`, keychains, cloud credentials, browser data and `.env` files are always refused.
- **Secrets stay out of child processes.** Commands, dev servers and the terminal run without your API keys and tokens.
- **The plan page is yours alone.** It's served only on this computer, behind a random token, and runs mockups in a sandbox.

### Your repository stays yours

- **Opening a folder changes nothing:** no commit and no `git init`. The agent edits the files in place, and `.spinui/`, where it keeps its plan and notes, is added to your `.gitignore`.
- **No commits you didn't ask for.** The agent's changes wait in `git status` for you to review. Ask it to commit and it commits just that work, and it pushes only if you ask. In a project SpinUI made itself, each task becomes one commit.
- **Undo by turn.** SpinUI snapshots your working tree under `refs/spinui/` at the start and end of every turn. Undoing a turn puts back exactly the files it changed and leaves your own edits alone. What was on disk is saved under `refs/spinui/safety/` first, so an undo can be undone too.
- **Packages and secrets are never committed:** commits SpinUI makes leave out `node_modules`, virtual environments, `.env` files and `*.pem` keys.
- **Nothing is reset or deleted on its own.** Failing tests roll the project back only if you set `SPINUI_AUTO_ROLLBACK=1`, never in a folder you opened, and old sessions are deleted only if you set `SPINUI_RETENTION_DAYS`.

## Developing SpinUI

```bash
cp .env.example .env    # keys for local development
go run . web            # browser IDE
go run .                # terminal UI on this repo
make check              # gofmt, vet, tests
make dist               # release archives for every platform, into dist/
```

Pushing a version tag such as `v1.2.3` runs the tests, builds the macOS, Linux and Windows archives, test-installs them with `install.sh` and `install.ps1`, and publishes them with a `checksums.txt` as a GitHub release.

## License

[MIT](LICENSE) © Dike Victor Pascal
