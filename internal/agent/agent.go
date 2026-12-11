package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"spinui/internal/llm"
	"spinui/internal/tools"
	"strings"
	"time"
)

// systemPrompt is defined in prompt.go to keep agent.go manageable.

type Agent struct {
	llm      *llm.Client
	tools    *tools.Registry
	max      int
	approval ApprovalHandler
	healer   *SelfHealer
}

// New creates an agent with default settings.
func New(client *llm.Client, registry *tools.Registry) *Agent {
	return &Agent{
		llm:    client,
		tools:  registry,
		max:    maxIterations(),
		healer: NewSelfHealer(DefaultSelfHealConfig()),
	}
}

// SetApprovalHandler gates sensitive tools (e.g. run_command) behind user consent.
func (a *Agent) SetApprovalHandler(handler ApprovalHandler) {
	a.approval = handler
}

// Run executes the agent loop until the model finishes, or until it reaches
// MAX_ITERATIONS when that is set.
func (a *Agent) Run(ctx context.Context, task string) (string, error) {
	return a.RunWithEvents(ctx, task, nil)
}

// RunWithEvents executes the agent loop and emits live updates for the UI.
func (a *Agent) RunWithEvents(ctx context.Context, task string, onEvent EventHandler) (string, error) {
	return a.RunWithMessages(ctx, []llm.Message{{Role: "user", Content: task}}, onEvent)
}

// RunWithMessages executes the agent loop using an existing conversation history.
func (a *Agent) RunWithMessages(ctx context.Context, history []llm.Message, onEvent EventHandler) (string, error) {
	emit := func(e Event) bool {
		if onEvent == nil {
			return true
		}
		return onEvent(e)
	}

	task := taskForClassification(history)
	messages := make([]llm.Message, 0, len(history)+1)
	profileName, _ := systemPromptForTask(task)
	if !emit(Event{Type: "context", Name: profileName}) {
		return "", ctx.Err()
	}

	// Build enriched prompt with trimmed design system, plus any reinforcement
	// the selected model needs to actually follow it.
	enrichedPrompt := BuildSystemPromptForModel(task, a.llm.Model())
	lean := a.leanLocal()
	leanProject := ""
	if lean && a.tools != nil {
		leanProject = a.tools.ActiveProjectName()
	}
	if lean {
		// Small local models get their own short prompt (local_lean.go); the
		// memory and skills digests point at tools lean mode doesn't offer.
		enrichedPrompt = ""
	} else if a.tools != nil {
		if brainDigest := a.tools.BrainDigest(task); brainDigest != "" {
			enrichedPrompt += "\n\n" + brainDigest
		}
		if digest := a.tools.MemoryDigest(task, 8); digest != "" {
			enrichedPrompt += "\n\n" + digest
		}
		if rules := loadProjectInstructions(a.tools); rules != "" {
			enrichedPrompt += "\n\n" + rules
		}
		// Skills land close to the end of the system prompt so matched skills
		// stay top-of-mind and get loaded via use_skill before coding starts.
		if digest, _ := a.tools.SkillsDigestForTask(task); digest != "" {
			enrichedPrompt += "\n\n" + digest
		}
	}
	var leanDefs []llm.ToolDefinition
	if lean {
		leanDefs = leanTools(toLLMTools(a.tools.Definitions()))
		enrichedPrompt = leanSystemPrompt(leanProject, leanDefs)
		if rules := loadProjectInstructions(a.tools); rules != "" {
			enrichedPrompt += "\n\n" + rules
		}
		history = leanUserMessages(history)
	}

	// Focus the run on the first open sub-goal of the approved plan, and add a
	// deterministic resume message when the user is continuing an interrupted
	// run. This layers on top of (does not replace) the truncation recovery in
	// truncate_continue.go.
	var resumeMsg string
	if plan, cp, ok := a.loadPlanState(); ok {
		if directive := plan.SubGoalDirective(); directive != "" {
			enrichedPrompt += "\n\n" + directive
		}
		if userAskedToContinue(task) {
			resumeMsg = a.resumeDirective(plan, cp)
		}
	}

	messages = append(messages, llm.Message{Role: "system", Content: enrichedPrompt})
	messages = append(messages, history...)
	if resumeMsg != "" {
		messages = append(messages, llm.Message{Role: "user", Content: resumeMsg})
	}

	// Surface the SuiCode routing decision up front so the UI can badge the
	// chosen sub-model before the first token streams.
	if a.llm.IsOrchestrator() {
		if dec, ok := a.llm.ResolveRoute(messages); ok {
			emit(Event{
				Type:    "route",
				Name:    dec.Role,
				Content: dec.Provider,
				Output:  dec.Model,
				Args:    dec.Reason,
			})
		}
	}

	// Hop to the next healthy SuiCode sub-model when the current one goes down.
	a.llm.OnFailover = func(from, to llm.RouteDecision, reason error) {
		ev := Event{
			Type:    "failover",
			Name:    from.Provider,
			Content: from.Model,
			Output:  to.Provider,
			Args:    to.Model,
		}
		if reason != nil {
			ev.Error = reason.Error()
		}
		emit(ev)
	}

	toolDefs := toLLMTools(a.tools.Definitions())
	if lean {
		toolDefs = leanDefs
	}
	gitService := a.tools.Git()

	var taskMsg string
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			if s, ok := messages[i].Content.(string); ok {
				taskMsg = s
				// Strip out the workspace context if present
				if idx := strings.Index(taskMsg, "]\n\n"); idx >= 0 && strings.HasPrefix(taskMsg, "[Workspace context:") {
					taskMsg = taskMsg[idx+3:]
				}
			} else if parts, ok := messages[i].Content.([]llm.ContentPart); ok {
				for _, p := range parts {
					if p.Type == "text" {
						taskMsg += p.Text + " "
					}
				}
				taskMsg = strings.TrimSpace(taskMsg)
				if idx := strings.Index(taskMsg, "]\n\n"); idx >= 0 && strings.HasPrefix(taskMsg, "[Workspace context:") {
					taskMsg = taskMsg[idx+3:]
				}
			}
			break
		}
	}

	// The turn's git (git_commit.go): the open project's uncommitted work is
	// snapshotted before the agent touches it, a project SpinUI created gets one
	// commit when the turn ends, and the user's own repository gets none.
	tg := a.beginTurnGit(gitService, emit, taskMsg)
	defer tg.finish()

	sawToolsThisRun := false
	var skillsUsed []string // skills loaded this turn, for the reply's badges
	guard := &loopGuard{}
	scriptCleanup := newScriptCleanupTracker()
	var trunc truncRecovery
	prefetch := NewPrefetcher()
	budgetWarned := false
	leanNudges := 0               // lean mode: times the model was asked to save pasted code
	var leanSaved []string        // lean mode: files saved this run, named back to the model
	leanDone := map[string]bool{} // lean mode: calls already made this run
	var pages pageWatch           // pages changed this run, checked in a browser before finishing
	autoTestDecisions := make(testApprovals)
	resetErrorLearner(a.tools)

	for step := 1; a.max <= 0 || step <= a.max; step++ {
		clearToolCache(a.tools)
		if !emit(Event{Type: "step", Step: step}) {
			return "", ctx.Err()
		}

		// Warm the read-only tool cache in the background while the model streams.
		// Project-type detection is cheap and emitted synchronously; the warm list
		// itself runs fire-and-forget so it can never block the loop or the UI.
		if a.tools != nil {
			pt := detectProjectType(a.tools, a.tools.ActiveProjectName())
			if !emit(Event{Type: "prefetch", Name: string(pt), Content: "Warming read-only tool cache"}) {
				return "", ctx.Err()
			}
			go prefetch.WarmContext(ctx, a.tools)
		}

		if a.max > 0 && a.max-step+1 == 3 {
			messages = append(messages, llm.Message{
				Role:    "user",
				Content: "[Step budget: about 3 steps left. Finish current work and reply with a summary — avoid new tool calls unless critical.]",
			})
		}

		recoveredFromRetry := false
		notifiedRetryOK := false
		stepStarted := time.Now()
		reply, err := a.llm.StreamChat(ctx, messages, toolDefs, func(delta llm.Message) {
			// Tell the UI the socket is back as soon as the recovered stream
			// produces anything — waiting until StreamChat returns leaves the
			// "reconnecting" banner up for the whole successful reply.
			if recoveredFromRetry && !notifiedRetryOK {
				notifiedRetryOK = true
				emit(Event{Type: "retry_ok"})
			}
			if delta.ReasoningContent != "" {
				emit(Event{Type: "reasoning", Step: step, Content: delta.ReasoningContent})
			}
			if s := llm.MessageString(delta); s != "" {
				emit(Event{Type: "token", Step: step, Content: s})
			}
		}, func(attempt, maxAttempts int, retryErr error) {
			recoveredFromRetry = true
			notifiedRetryOK = false
			emit(Event{
				Type:    "retry",
				Step:    attempt,
				Content: fmt.Sprintf("Connection issue — reconnecting to %s (attempt %d of %d)…", a.llm.Config().Provider, attempt, maxAttempts),
				Name:    retryReason(retryErr),
			})
		})

		if err != nil {
			emit(Event{Type: "error", Error: err.Error()})
			return "", fmt.Errorf("LLM call failed: %w", err)
		} else if recoveredFromRetry && !notifiedRetryOK {
			emit(Event{Type: "retry_ok"})
		}
		recoveredFromRetry = false

		if reply.Usage != nil {
			latencyMs := time.Since(stepStarted).Milliseconds()
			costUSD := a.llm.RecordUsage(reply.Usage, latencyMs)
			emit(Event{
				Type:             "usage",
				Step:             step,
				PromptTokens:     reply.Usage.PromptTokens,
				CompletionTokens: reply.Usage.CompletionTokens,
				TotalTokens:      reply.Usage.TotalTokens,
				UsageEstimated:   reply.Usage.Estimated,
				CostUSD:          costUSD,
				LatencyMs:        latencyMs,
			})
			if !budgetWarned && a.llm.BudgetExceeded() {
				budgetWarned = true
				emit(Event{
					Type:    "budget",
					Step:    step,
					Content: fmt.Sprintf("Spend budget exceeded — routing toward cheaper models (total: $%.4f)", a.llm.MeterTotalCostUSD()),
					CostUSD: a.llm.MeterTotalCostUSD(),
				})
			}
		}

		if lean {
			reply.ToolCalls = leanFixPaths(reply.ToolCalls, leanProject)
			if leanRepeatsOnly(a.tools, reply.ToolCalls, leanDone) {
				// Nothing new: the model is sending finished work again, so the
				// run is done. Its words, if any, are the answer.
				reply.ToolCalls = nil
				reply.FinishReason = "stop"
				if strings.TrimSpace(llm.MessageString(reply)) == "" {
					reply.Content = "Done. Saved " + strings.Join(leanSaved, ", ") + "."
				}
			}
			for _, c := range reply.ToolCalls {
				leanDone[leanCallKey(c)] = true
			}
		}
		messages = append(messages, reply)

		if len(reply.ToolCalls) == 0 {
			if lean && leanNudges < 2 && reply.FinishReason != "length" {
				if nudge, ok := leanCodeNudge(llm.MessageString(reply), leanProject); ok {
					leanNudges++
					emit(Event{Type: "continue", Step: step, Content: "Saving the code to files"})
					messages = append(messages, llm.Message{Role: "user", Content: nudge})
					continue
				}
			}
			if reply.FinishReason == "length" {
				// Hit max_tokens with no tool calls — keep the loop alive and
				// steer toward tools instead of more prose (see truncate_continue.go).
				trunc.noteLength()
				emit(Event{Type: "continue", Step: step, Content: "The reply was cut off — continuing"})
				messages = append(messages, llm.Message{
					Role:    "user",
					Content: lengthContinuePrompt(trunc.consecutiveLength),
				})
				continue
			}

			// Model stopped without tools right after a truncation episode —
			// soft-resume a few times so the user does not have to type "continue".
			if resumeMsg, ok := trunc.trySoftResume(); ok {
				emit(Event{Type: "continue", Step: step, Content: "Resuming after the cut-off reply"})
				messages = append(messages, llm.Message{
					Role:    "user",
					Content: resumeMsg,
				})
				continue
			}

			replyText := llm.MessageString(reply)
			// Thinking only, with no text and no tool call: ask quietly for the
			// reply. It isn't a stall, so no "stopped mid-task" and no push to work.
			if askMsg, ok := trunc.tryEmptyReply(replyText); ok {
				messages = append(messages, llm.Message{
					Role:    "user",
					Content: askMsg,
				})
				continue
			}

			openPlan := planHasOpenTodos(a.tools)
			// A greeting sets no task: never push the reply to it into work.
			smallTalkOnly := isSmallTalk(taskMsg) && !openPlan
			if resumeMsg, ok := trunc.tryIncompleteResume(replyText, openPlan, sawToolsThisRun, userAskedToContinue(taskMsg)); ok && !smallTalkOnly {
				emit(Event{Type: "continue", Step: step, Content: "The reply stopped mid-task — continuing"})
				messages = append(messages, llm.Message{
					Role:    "user",
					Content: resumeMsg,
				})
				continue
			}

			// Open the pages this run changed in a browser; problems go back
			// to the model before it may finish.
			fix, checkNote := a.autoCheckPages(ctx, step, emit, &pages)
			if fix != nil {
				messages = append(messages, *fix)
				continue
			}

			if note := scriptCleanup.sweepRemaining(a.tools); note != "" {
				emit(Event{Type: "token", Content: note})
			}
			tg.finish()
			answer := replyText + checkNote
			emit(Event{Type: "done", Answer: answer})
			return answer, nil
		}

		if a.max > 0 && step >= a.max {
			break
		}

		sawToolsThisRun = true
		mutatedProjects := make(map[string]bool)
		sawIncompleteToolArgs := false

		// Fast path: when the model batches multiple read-only calls (e.g. read
		// several files, grep + list_dir), run them concurrently and feed the
		// results back in order. This cuts per-step latency without changing
		// behavior, since none of these tools mutate state or need approval.
		if canParallelize(reply.ToolCalls) {
			var pErr error
			messages, pErr = a.runParallelTools(ctx, step, reply.ToolCalls, guard, emit, messages, mutatedProjects, scriptCleanup)
			if pErr != nil {
				return "", pErr
			}
			messages = a.injectTestFeedback(ctx, step, emit, messages, mutatedProjects, autoTestDecisions)
			// Git: a batch of writes counts toward the turn's commit too.
			tg.stepChanged(mutatedProjects)
			if reply.FinishReason == "length" {
				trunc.noteLength()
				emit(Event{Type: "continue", Step: step, Content: "The reply was cut off — continuing"})
				messages = append(messages, llm.Message{
					Role:    "user",
					Content: toolLengthContinuePrompt(),
				})
			} else {
				trunc.noteToolProgress()
			}
			continue
		}

		var stepImages []llm.StoredImage // pictures view_image asked to see, passed on after the step
		leanStepFailed := false          // lean mode: a call in this step failed or was refused
		for _, call := range reply.ToolCalls {
			toolName := call.Function.Name
			args := call.Function.Arguments

			if !emit(Event{Type: "tool_call", Step: step, Name: toolName, Args: args}) {
				return "", ctx.Err()
			}

			if args != "" && !json.Valid([]byte(args)) {
				if handled, result, fileChange, execArgs := a.trySalvageFileWrite(toolName, args); handled {
					sawIncompleteToolArgs = true
					trunc.noteSalvageOrIncompleteTool()
					if fileChange.Path != "" {
						a.healer.Tracker().RecordMutation(fileChange.Path)
						a.trackProject(mutatedProjects, fileChange.Path)
						if result.Error == "" {
							pages.noteChange(a.tools, fileChange.Path)
						}
						if toolName == "write_file" || toolName == "append_file" {
							scriptCleanup.recordWrite(fileChange.Path, fileChange.Change)
						}
					}
					if !emit(toolResultEvent(step, toolName, execArgs, result, fileChange)) {
						return "", ctx.Err()
					}
					messages = append(messages, llm.Message{
						Role:       "tool",
						ToolCallID: call.ID,
						Name:       toolName,
						Content:    formatToolResult(result),
					})
					continue
				}

				sawIncompleteToolArgs = true
				trunc.noteSalvageOrIncompleteTool()
				pathHint := extractPathFromArgs(args)
				msg := "tool arguments were incomplete (model output was truncated)."
				if pathHint != "" {
					msg += fmt.Sprintf(" Path: %s. Write a short stub with write_file, then add the rest in multiple append_file calls.", pathHint)
				} else {
					msg += " Retry with smaller content per call using write_file then append_file."
				}
				result := tools.Result{Error: msg}
				partialChange := FileChange{}
				if isFileMutationTool(toolName) && pathHint != "" {
					partialChange = FileChange{Path: pathHint, Change: "error"}
				}
				if !emit(toolResultEvent(step, toolName, args, result, partialChange)) {
					return "", ctx.Err()
				}
				messages = append(messages, llm.Message{
					Role:       "tool",
					ToolCallID: call.ID,
					Name:       toolName,
					Content:    formatToolResult(result),
				})
				continue
			}

			execArgs := args
			// Lean checks come before the approval prompt: the user shouldn't be
			// asked to allow a command (npm install with no package.json) that
			// would be refused anyway. A command the user edits and allows runs
			// as they wrote it.
			if lean {
				fixed, refusal := leanCheckCall(a.tools, toolName, execArgs)
				execArgs = fixed
				if refusal == "" && toolName == "write_file" {
					refusal = leanCheckRewrite(a.tools, execArgs, taskMsg)
				}
				if refusal == "" && toolName == "run_command" {
					refusal = leanCheckInit(a.tools, execArgs, taskMsg)
				}
				if refusal != "" {
					leanStepFailed = true
					result := tools.Result{Error: refusal}
					if !emit(toolResultEvent(step, toolName, execArgs, result, FileChange{})) {
						return "", ctx.Err()
					}
					messages = append(messages, llm.Message{
						Role:       "tool",
						ToolCallID: call.ID,
						Name:       toolName,
						Content:    formatToolResult(result),
					})
					continue
				}
			}
			runCmdNeedsApproval := toolName == "run_command" && commandNeedsApproval(a.tools, execArgs)
			toolCtx := ctx
			needsApproval := runCmdNeedsApproval || toolName == "ask_user" ||
				(toolName == "manage_plan" && isManagePlanSetArgs(args)) || tools.ExternalNeedsApproval(toolName) ||
				a.tools.NeedsApproval(toolName, execArgs)
			planJustApproved := false
			if needsApproval && a.approval != nil {
				approved, modifiedArgs, approvalErr := a.approval(ctx, toolName, execArgs)
				if approvalErr != nil {
					emit(Event{Type: "error", Error: approvalErr.Error()})
					// Add a synthetic tool result so the model sees the rejection
					// and can adjust, rather than losing all prior work.
					messages = append(messages, llm.Message{
						Role: "tool",
						Content: fmt.Sprintf(
							"Tool %q was rejected by the approval handler: %s. "+
								"Do NOT retry the same call — switch approach or ask the user.",
							toolName, approvalErr.Error()),
						ToolCallID: call.ID,
					})
					continue
				}
				if !approved {
					rejectMsg := "command cancelled by user"
					if tools.IsExternalTool(toolName) {
						rejectMsg = "The user declined this tool call. Do not retry it; continue another way or ask."
					}
					if toolName == "ask_user" {
						rejectMsg = "The user dismissed the follow-up questions. Continue with reasonable defaults, " +
							"or ask again only if a decision is truly blocking."
					} else if toolName == "manage_plan" {
						// What the user asked to change goes in the chat as their
						// message, kept with the turn for a reload.
						if feedback := extractManagePlanFeedback(modifiedArgs); feedback != "" {
							if !emit(Event{Type: "plan_feedback", Step: step, Content: feedback}) {
								return "", ctx.Err()
							}
						}
						revised := extractManagePlanContent(modifiedArgs)
						if revised != "" {
							rejectMsg = "The user revised your plan and did not approve execution yet. Their current plan draft is:\n\n" +
								revised +
								"\n\nUpdate the plan with manage_plan action=\"set\" to incorporate their intent, then wait for approval again. " +
								"Do not start file mutations or other implementation work until a plan is approved."
						} else {
							rejectMsg = "The user rejected the plan. Propose a revised plan with manage_plan action=\"set\". " +
								"Do not start file mutations until a plan is approved."
						}
					}
					result := tools.Result{Error: rejectMsg}
					if !emit(toolResultEvent(step, toolName, args, result, FileChange{})) {
						return "", ctx.Err()
					}
					messages = append(messages, llm.Message{
						Role:       "tool",
						ToolCallID: call.ID,
						Name:       toolName,
						Content:    formatToolResult(result),
					})
					continue
				}
				if toolName == "manage_plan" {
					planJustApproved = true
				}
				execArgs = modifiedArgs
				if toolName == "run_command" {
					// The user allowed this command, possibly after editing it.
					cmd, _ := extractRunCommandArgs(execArgs)
					toolCtx = tools.WithApprovedCommand(ctx, cmd)
				}
			}

			if guard.shouldBlockBeforeRun(toolName, execArgs) {
				result := tools.Result{Error: "blocked: identical call already failed repeatedly" + repeatedFailureGuidance(toolName)}
				if !emit(toolResultEvent(step, toolName, execArgs, result, FileChange{})) {
					return "", ctx.Err()
				}
				messages = append(messages, llm.Message{
					Role:       "tool",
					ToolCallID: call.ID,
					Name:       toolName,
					Content:    formatToolResult(result),
				})
				continue
			}

			var fileChange FileChange
			if isFileMutationTool(toolName) {
				fileChange = captureFileChange(a.tools, toolName, execArgs)
				if fileChange.Path != "" {
					a.healer.Tracker().RecordMutation(fileChange.Path)
					a.trackProject(mutatedProjects, fileChange.Path)
					switch toolName {
					case "write_file", "append_file":
						scriptCleanup.recordWrite(fileChange.Path, fileChange.Change)
					case "delete_file", "delete_dir":
						scriptCleanup.recordDelete(fileChange.Path)
					}
				}
			}

			result, _ := runToolCachedCtx(toolCtx, a.tools, toolName, execArgs)
			if changesFiles(toolName) {
				invalidateToolCache(a.tools)
			}
			if fileChange.Path != "" && result.Error == "" {
				pages.noteChange(a.tools, fileChange.Path)
			}
			if toolName == "check_page" {
				pages.noteOwnCheck(a.tools, execArgs, result)
			}
			if len(result.Images) > 0 {
				if a.llm != nil && llm.SupportsVision(a.llm.Config()) {
					for _, img := range result.Images {
						stepImages = append(stepImages, llm.StoredImage{Path: img.Path, DataURL: img.DataURL, MimeType: img.MimeType})
					}
				} else if toolName == "check_page" || toolName == "look_at_site" || toolName == "clone_site" ||
					toolName == "take_design" || toolName == "compare_design" {
					result.Images = nil // the report says it all in words
				} else {
					model := "this model"
					if a.llm != nil {
						model = a.llm.Config().Model
					}
					result = tools.Result{Error: fmt.Sprintf("the current model (%s) can't see images. Tell the user, and suggest switching to a model that can with /model (or the model picker in the IDE).", model)}
				}
			}
			toolMessage := formatToolResult(result)
			if lean {
				if result.Error != "" {
					leanStepFailed = true
				}
				if result.Error == "" && isFileMutationTool(toolName) && fileChange.Path != "" && !slices.Contains(leanSaved, fileChange.Path) {
					leanSaved = append(leanSaved, fileChange.Path)
				}
				toolMessage += leanResultHint(toolName, result.Error != "", leanSaved)
			}
			if planJustApproved && result.Error == "" {
				toolMessage += "\n\n[SYSTEM — PLAN APPROVED] The user clicked Build and approved this plan. " +
					"Start implementing the incomplete todos IMMEDIATELY with tools (edit_file / write_file / run_command as needed). " +
					"Do NOT ask whether the plan looks good. Do NOT wait for a typed \"yes\". Do NOT only summarize — begin the first incomplete step now. " +
					"As you finish each step, update checkboxes with manage_plan action=\"set\"."
			}

			// Auto-heal: when edit_file fails, read the target file and inject a
			// bounded snippet around the nearest match to old_str so the model can
			// construct a correct old_str without an extra round-trip.
			if result.Error != "" && toolName == "edit_file" {
				if path, oldStr := editArgsFromJSON(execArgs); path != "" {
					readResult, _ := runToolCached(a.tools, "read_file", readFileArgs(path))
					if readResult.Error == "" {
						toolMessage += "\n\n[Edit retry anchor:\n\n" +
							suggestEditAnchor(path, readResult.Output, oldStr) +
							"\nEdit your old_str to match the EXACT text above (including whitespace and indentation).]"
					}
				}
			}

			if toolName == "run_command" && result.Error == "" {
				command, cwd := extractRunCommandArgs(execArgs)
				if note := scriptCleanup.cleanupAfterRun(a.tools, command, cwd, true); note != "" {
					toolMessage += note
				}
			}

			if _, note := guard.observe(toolName, execArgs, result); note != "" {
				toolMessage += note
			}
			if result.Error != "" {
				learnFromFailure(a.tools, toolName, execArgs, result.Error)
			} else if toolName == "use_skill" {
				var sk struct {
					Name string `json:"name"`
				}
				if json.Unmarshal([]byte(execArgs), &sk) == nil && sk.Name != "" && !slices.Contains(skillsUsed, sk.Name) {
					skillsUsed = append(skillsUsed, sk.Name)
					emit(Event{Type: "skills", Content: strings.Join(skillsUsed, ",")})
				}
			} else if !lean && (toolName == "spinui_skills" || toolName == "project_brain" || (fileChange.Path != "" && strings.Contains(fileChange.Path, ".spinui/skills/"))) {
				// Refresh tool definitions so use_skill becomes callable in this
				// same turn right after installing or creating a skill.
				toolDefs = toLLMTools(a.tools.Definitions())
			}

			if !emit(toolResultEvent(step, toolName, execArgs, result, fileChange)) {
				return "", ctx.Err()
			}

			messages = append(messages, llm.Message{
				Role:       "tool",
				ToolCallID: call.ID,
				Name:       toolName,
				Content:    toolMessage,
			})
		}

		// The images view_image fetched go to the model as a picture message
		// right after the tool results (tool results themselves are text).
		if len(stepImages) > 0 {
			var names []string
			for _, img := range stepImages {
				names = append(names, img.Path)
			}
			messages = append(messages, llm.BuildVisionMessage("Here are the pictures from this step: "+strings.Join(names, ", "), stepImages))
		}

		// Self-healing: run lint on mutated files and inject feedback
		messages = a.injectLintFeedback(step, emit, messages)

		// Auto-run the project's test suite after mutations and inject failures.
		messages = a.injectTestFeedback(ctx, step, emit, messages, mutatedProjects, autoTestDecisions)

		// Error pattern guidance: accumulate and inject corrective feedback
		if guidance := errorGuidance(a.tools); guidance != "" {
			emit(Event{Type: "error_pattern", Content: guidance, Step: step})
			messages = append(messages, llm.Message{
				Role:    "user",
				Content: guidance,
			})
		}

		// Progress tracking: warn when approaching step budget
		if progMsg := trackStep(a.tools, step); progMsg != "" {
			emit(Event{Type: "progress", Content: progMsg, Step: step})
			messages = append(messages, llm.Message{
				Role:    "user",
				Content: progMsg,
			})
		}

		// Git: note what this step changed (committed when the turn ends).
		tg.stepChanged(mutatedProjects)

		// Cut off mid-tool-call: nudge the next step instead of waiting for the user.
		if reply.FinishReason == "length" {
			trunc.noteLength()
			emit(Event{Type: "continue", Step: step, Content: "The reply was cut off — continuing"})
			messages = append(messages, llm.Message{
				Role:    "user",
				Content: toolLengthContinuePrompt(),
			})
		} else if !sawIncompleteToolArgs {
			trunc.noteToolProgress()
		}

		// Lean mode: a reply that saved its files and closed with a summary
		// is the last step. Asking a small model again only gets the same
		// files back, which costs minutes on a laptop.
		if lean && !leanStepFailed && !sawIncompleteToolArgs && reply.FinishReason != "length" &&
			messages[len(messages)-1].Role == "tool" && leanClosingWords(llm.MessageString(reply)) {
			fix, checkNote := a.autoCheckPages(ctx, step, emit, &pages)
			if fix != nil {
				messages = append(messages, *fix)
				continue
			}
			if note := scriptCleanup.sweepRemaining(a.tools); note != "" {
				emit(Event{Type: "token", Content: note})
			}
			tg.finish()
			answer := llm.MessageString(reply) + checkNote
			emit(Event{Type: "done", Answer: answer})
			return answer, nil
		}
	}

	if note := scriptCleanup.sweepRemaining(a.tools); note != "" {
		emit(Event{Type: "token", Content: note})
	}
	tg.finish()
	return a.finishWithWrapUp(ctx, messages, emit, taskMsg)
}

// trackProject notes which project a file change landed in. With a tool
// registry it asks the registry, which routes a bare path such as "note.txt"
// to the open project; without one it reads the project from the path.
func (a *Agent) trackProject(projects map[string]bool, path string) {
	if a.tools != nil {
		if p := a.tools.ProjectForPath(path); p != "" && !strings.HasPrefix(p, ".") {
			projects[p] = true
		}
		return
	}
	trackProject(projects, path)
}

func trackProject(projects map[string]bool, path string) {
	if idx := strings.Index(path, "/"); idx > 0 {
		proj := path[:idx]
		if proj != "" && !strings.HasPrefix(proj, ".") {
			projects[proj] = true
		}
	}
}

func (a *Agent) finishWithWrapUp(ctx context.Context, messages []llm.Message, emit func(Event) bool, taskMsg string) (string, error) {
	wrapStep := a.max + 1
	wrapMessages := append([]llm.Message{}, messages...)

	// Build verification prompt if file work was done
	verifyPrompt := buildVerificationInjection(taskMsg, messages)
	wrapContent := fmt.Sprintf(
		"You hit the step limit (%d). Do NOT call any tools. Reply with a concise summary: what you completed, which project/files changed, and, if work is incomplete, what remains. SpinUI offers the user a way to pick up from here, so don't explain how to continue.",
		a.max,
	)
	if verifyPrompt != "" {
		wrapContent += "\n" + verifyPrompt
	}

	wrapMessages = append(wrapMessages, llm.Message{
		Role:    "user",
		Content: wrapContent,
	})

	reply, err := a.llm.StreamChat(ctx, wrapMessages, nil, func(delta llm.Message) {
		if delta.ReasoningContent != "" {
			emit(Event{Type: "reasoning", Step: wrapStep, Content: delta.ReasoningContent})
		}
		if s := llm.MessageString(delta); s != "" {
			emit(Event{Type: "token", Step: wrapStep, Content: s})
		}
	}, nil)
	if err == nil {
		answer := strings.TrimSpace(llm.MessageString(reply))
		if answer != "" && len(reply.ToolCalls) == 0 {
			emit(Event{Type: "done", Answer: answer, Partial: true, Step: a.max})
			return answer, nil
		}
	}

	if last := lastAssistantContent(messages); last != "" {
		answer := fmt.Sprintf(
			"I reached the step limit (%d) before finishing. Here's the latest progress:\n\n%s\n\nSend another message in this chat to continue where I left off.",
			a.max,
			last,
		)
		emit(Event{Type: "done", Answer: answer, Partial: true, Step: a.max})
		return answer, nil
	}

	// Absolute fallback: wrap-up failed and no assistant content to replay.
	// Don't abort — the generated files are already on disk. Return a graceful
	// partial answer so the user can continue.
	fallback := fmt.Sprintf(
		"Reached step limit (%d). The project files on disk should reflect all progress so far. Send another message in this chat (e.g. \"continue\") to pick up where I left off.",
		a.max,
	)
	emit(Event{Type: "done", Answer: fallback, Partial: true, Step: a.max})
	return fallback, nil
}

func lastAssistantContent(messages []llm.Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "assistant" && strings.TrimSpace(llm.MessageString(messages[i])) != "" {
			return llm.MessageString(messages[i])
		}
	}
	return ""
}

func toLLMTools(defs []map[string]any) []llm.ToolDefinition {
	out := make([]llm.ToolDefinition, len(defs))
	for i, d := range defs {
		fn, _ := d["function"].(map[string]any)
		out[i] = llm.ToolDefinition{
			Type: "function",
			Function: llm.FunctionDefinition{
				Name:        fmt.Sprint(fn["name"]),
				Description: fmt.Sprint(fn["description"]),
				Parameters:  fn["parameters"].(map[string]any),
			},
		}
	}
	return out
}

func isFileMutationTool(name string) bool {
	switch name {
	case "write_file", "append_file", "edit_file", "delete_file", "delete_dir":
		return true
	default:
		return false
	}
}

func toolResultEvent(step int, toolName, args string, result tools.Result, change FileChange) Event {
	event := Event{
		Type:     "tool_result",
		Step:     step,
		Name:     toolName,
		Output:   result.Output,
		Error:    result.Error,
		Args:     args,
		ExitCode: result.ExitCode,
		Shots:    result.Shots,
		Problems: result.Problems,
	}
	// The shell tool leaves out a bare "exit status N" when the output explains
	// the failure (that is what the model reads), but a UI must still show the
	// command as failed.
	if toolName == "run_command" && event.Error == "" && result.ExitCode != 0 {
		event.Error = fmt.Sprintf("exit status %d", result.ExitCode)
	}
	if change.Path != "" {
		event.Path = change.Path
		event.Change = change.Change
		event.OldContent = change.OldContent
		event.NewContent = change.NewContent
		event.LinesAdded = change.LinesAdded
		event.LinesRemoved = change.LinesRemoved
	}
	return event
}

var pathFromArgsRE = regexp.MustCompile(`"path"\s*:\s*"((?:\\.|[^"\\])*)"`)

func extractPathFromArgs(args string) string {
	var partial struct {
		Path string `json:"path"`
	}
	if json.Unmarshal([]byte(args), &partial) == nil && partial.Path != "" {
		return partial.Path
	}
	if m := pathFromArgsRE.FindStringSubmatch(args); len(m) > 1 {
		return strings.ReplaceAll(m[1], `\"`, `"`)
	}
	return ""
}

func isManagePlanSetArgs(args string) bool {
	var partial struct {
		Action string `json:"action"`
	}
	if json.Unmarshal([]byte(args), &partial) != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(partial.Action), "set")
}

func extractManagePlanContent(args string) string {
	var partial struct {
		Content string `json:"content"`
	}
	if json.Unmarshal([]byte(args), &partial) == nil {
		return strings.TrimSpace(partial.Content)
	}
	return ""
}

// extractManagePlanFeedback is what the user asked to change, when the
// approval handler sends a plan back with it.
func extractManagePlanFeedback(args string) string {
	var partial struct {
		Feedback string `json:"feedback"`
	}
	if json.Unmarshal([]byte(args), &partial) == nil {
		return strings.TrimSpace(partial.Feedback)
	}
	return ""
}

func formatToolResult(r tools.Result) string {
	if r.Error != "" {
		if r.Output != "" {
			return fmt.Sprintf("Error: %s\nOutput: %s", r.Error, r.Output)
		}
		return "Error: " + r.Error
	}
	if r.Output == "" {
		return "(no output)"
	}
	return r.Output
}

func retryReason(err error) string {
	if err == nil {
		return "network"
	}
	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "timeout"):
		return "timeout"
	case strings.Contains(lower, "connection reset"), strings.Contains(lower, "broken pipe"):
		return "connection lost"
	case strings.Contains(lower, "no such host"), strings.Contains(lower, "network is unreachable"):
		return "offline"
	default:
		return "network"
	}
}
