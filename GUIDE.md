# HyperHat — Harness for AI Pro Assessments Guide

Welcome to the **HyperHat Harness** developer guide! This document explains the architecture, design principles, and mechanics of the harness, along with how to run professional AI agent assessments locally.

---

## 📖 Table of Contents

1. [What Is HyperHat?](#what-is-hyperhat)
2. [Core Architecture](#core-architecture)
3. [Agent Mechanics & Loop](#agent-mechanics--loop)
4. [Self-Healing & Quality Feedback](#self-healing--quality-feedback)
5. [Advanced Features](#advanced-features)
6. [File-by-File Walkthrough](#file-by-file-walkthrough)
7. [Running Assessments](#running-assessments)

---

## What Is HyperHat?

HyperHat is a premium **AI agent execution and assessment harness**. Rather than a generic app generator, it is designed to measure, evaluate, and benchmark LLMs as they attempt to solve software engineering tasks in real time.

```
You ──task/prompt──► HyperHat Harness ──messages──► Target LLM
                           ▲                          │
                           │                          ▼
                           └────auto-feedback◄─── Tool Calls / Execution
                                  (Git & Linters)
```

As the target model processes your request, HyperHat executes its file operations and terminal instructions inside a secure, sandboxed workspace, logs every git revision, automatically runs syntax checkers/linters, and tracks agent capability indicators.

---

## Core Architecture

HyperHat is split into a **Go Backend** (providing speed, concurrency, and local tool execution) and a **React-like IDE Web Interface** (providing visual inspection of files, git history, and agent state in real time).

### 1. Workspace Isolation
Each assessment session gets a unique workspace folder.
By default, files are created in your operating system's default config directory under `HyperHat/` or `./generated` if `SPINUI_DATA_DIR` is set in your `.env`.

### 2. Git Version-Control
HyperHat initializes a local git repository in every workspace automatically. Each tool call that modifies files is committed as a unique revision:
- This allows tracking agent "edit distance" and step progression.
- Users can roll back the workspace to any previous step using the git timeline in the visual panel.

---

## Agent Mechanics & Loop

The agent orchestrator inside HyperHat operates as a classic state-machine loop:

1. **State Gathering**: Read the workspace structure, read existing agent plans, design guidelines, and latest lint feedback.
2. **Context Trim**: Trim and summarize prompts to feed the model only the relevant files and system guides (saving up to 40% in token overhead).
3. **Execution**: The LLM chooses to either reply with a message or call a tool (e.g., `write_file`, `edit_file`, `run_command`).
4. **Validation (Self-Healing)**: If files are written, HyperHat runs syntax linters. If errors are found, they are formatted as system feedback for the next turn.

---

## Advanced Features

### 🧠 Task Planner (`.spinui/plan.md`)
The harness utilizes the `manage_plan` tool to mandate that the agent creates and continuously updates a structured markdown checklist. This allows assessors to watch the agent's step-by-step logic and pivot actions.

### ✂️ High-Efficiency Surgical Edits
HyperHat instructs models to prefer `edit_file` (targeted search-and-replace) rather than fully rewriting files. This makes execution:
- Extremely fast and cost-effective.
- Free of truncation errors.
- Trackable with clean, diff-based git commits.

### 🛡️ Consent Gated Tool Execution
All safe read/write operations execute automatically, but shell/terminal commands (like `npm run build`, `python main.py`) are queued in a **Pending Approval** state. Assessors must review and approve or deny the command before it runs.

---

## File-by-File Walkthrough

- **`main.go`**: Entry point. Loads environments, initializes dependencies, and starts the web panel on port `8080`.
- **`internal/server/`**: Custom HTTP/WebSocket API server handling workspace streaming, file exploration, model configuration, and server-sent event (SSE) streams.
- **`internal/agent/`**: Core orchestrator and agent loops. Extends capabilities by setting prompt context and loading on-demand skills.
- **`internal/tools/`**: Go implementation of system capabilities (e.g., file find, grep, directory explorer, execution approval tracker).

---

## Running Assessments

1. Set up your `.env` key configurations.
2. Launch with `go run .`.
3. Open `http://localhost:8080`.
4. Enter an engineering task, and observe the target model navigate, design, write, test, lint, and finalize its implementation within the HyperHat sandbox.
