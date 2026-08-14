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
- **Vision input** — paste screenshots and mockups into the chat for the agent to work from.

---

## Quick start

### 1. Configure a provider

```bash
cp .env.example .env
```

Add at least one API key to `.env` (`DEEPSEEK_API_KEY` is the default provider).

### 2. Run it

```bash
go run .
```

Open **http://localhost:8080**.

### 3. Start a project

The start screen gives you three ways in:

- **New project** — creates an empty folder in your workspace.
- **Open folder** — points SpinUI at code that already exists on your machine, by full path. Files are edited in place, not copied.
- **Just describe it** — type what you want built and SpinUI names the project, creates it, and hands the task to the agent.

Switch between projects any time from the project menu in the top bar.

### CLI

For a one-shot run without the web UI:

```bash
go run . "add a health check endpoint to the server"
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

- **Local execution** — files and commands run on your machine, inside the workspace or an explicitly opened folder.
- **Consent-gated commands** — reads and writes are automatic; terminal commands, installs, and anything destructive require your approval in the UI.
- **Scoped file access** — the agent cannot reach paths outside the session workspace and the folders you have opened.

### Opening a folder

Opening a folder points the agent at code that lives outside the workspace, and it edits those files in place. Two things to know:

- SpinUI commits the folder's current contents before the agent's first change, so undo can never reach past the state you started from. If the folder isn't a git repo yet, it becomes one.
- Agent commits land on your current branch. They are ordinary commits — inspect them with `git log`, keep them, or drop them.

Undo is still destructive by design: it runs `git reset --hard` and `git clean -fd`, so uncommitted edits made *after* you opened the folder are discarded along with the agent's work. Point it at something you have backed up or under version control.

### Auto-test and auto-rollback

After the agent changes files, SpinUI detects and runs that project's test suite. **If the tests fail, the project is reset to its last commit** (`git reset --hard` + `git clean -fd`) so the model retries from a known-green state — the chat shows a card when this happens. Both behaviors are on by default; set `SPINUI_AUTO_ROLLBACK=0` (or `SPINUI_AUTO_TEST=0`) in `.env` to turn them off.

---

## License

[MIT](LICENSE) © Dike Victor Pascal
