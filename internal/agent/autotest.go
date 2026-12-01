package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"spinui/internal/llm"
	"spinui/internal/tools"
)

// autoTestEnabled reports whether the agent should auto-run a project's test
// suite after mutating its files. Enabled by default; set SPINUI_AUTO_TEST=0
// to disable.
func autoTestEnabled() bool {
	return os.Getenv("SPINUI_AUTO_TEST") != "0"
}

// autoRollbackEnabled reports whether the agent should git-rollback a project
// when its freshly-run tests fail. Off unless SPINUI_AUTO_ROLLBACK=1: a reset
// runs `git reset --hard` + `git clean -fd`, and tests fail mid-task for many
// reasons that are not the agent's last edit.
func autoRollbackEnabled() bool {
	return strings.TrimSpace(os.Getenv("SPINUI_AUTO_ROLLBACK")) == "1"
}

// suiteCouldNotRun reports results where the test command itself did not get
// to judge the code: the runner is missing, it timed out, it found no tests,
// or the project still has npm's placeholder test script. None of those may
// count as a failure, let alone trigger a rollback.
func suiteCouldNotRun(command string, res tools.Result) bool {
	if res.ExitCode == 127 || res.ExitCode == -1 {
		return true
	}
	if strings.HasPrefix(strings.TrimSpace(command), "pytest") && res.ExitCode == 5 {
		return true // pytest: no tests collected
	}
	text := strings.ToLower(res.Error + "\n" + res.Output)
	for _, marker := range []string{
		"command not found",
		"executable file not found",
		"is not recognized as an internal or external command",
		"no module named pytest",
		"timed out",
		"error: no test specified",
		"missing script: \"test\"",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

// autoTestTimeout bounds how long a single auto-test command may run. It is a
// soft cap layered above runShellCommand's own 5-minute hard cap.
func autoTestTimeout() time.Duration {
	if v := strings.TrimSpace(os.Getenv("AUTO_TEST_TIMEOUT")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return time.Duration(n) * time.Second
		}
	}
	return 120 * time.Second
}

// fileExists reports whether path exists and is a regular file.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// npmTestScript reports whether package.json declares a "test" script.
func npmTestScript(manifestPath string) bool {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return false
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return false
	}
	if pkg.Scripts == nil {
		return false
	}
	_, ok := pkg.Scripts["test"]
	return ok
}

// detectTestCommand returns the test command to run for a project, or "" when
// no supported test suite is present. Detection is manifest-based and
// deterministic: go.mod -> "go test ./...", package.json (with a test script)
// -> "npm test", Python project -> "pytest".
func detectTestCommand(reg *tools.Registry, project string) string {
	if reg == nil {
		return ""
	}
	abs, err := reg.ProjectAbsPath(project)
	if err != nil {
		return ""
	}

	if fileExists(filepath.Join(abs, "go.mod")) {
		return "go test ./..."
	}
	if fileExists(filepath.Join(abs, "package.json")) && npmTestScript(filepath.Join(abs, "package.json")) {
		return "npm test"
	}
	for _, m := range []string{"pyproject.toml", "pytest.ini", "requirements.txt"} {
		if fileExists(filepath.Join(abs, m)) {
			return "pytest"
		}
	}
	return ""
}

func isCommandSafetyBlock(err string) bool {
	return strings.Contains(strings.ToLower(err), "not allowed for safety")
}

// runTestCommand executes a single test command in the given project with a
// timeout bounded by both ctx and autoTestTimeout(). It reuses the sandboxed
// run_command tool via RunContext so cancelling the run kills the child process
// instead of leaking it.
func runTestCommand(ctx context.Context, reg *tools.Registry, project, command string) tools.Result {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return tools.Result{Error: err.Error(), ExitCode: -1}
	}
	timeout := autoTestTimeout()
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args, _ := json.Marshal(map[string]string{"command": command, "cwd": project})
	res := reg.RunContext(runCtx, "run_command", string(args))
	if runCtx.Err() == context.DeadlineExceeded && ctx.Err() == nil {
		return tools.Result{
			Error:    fmt.Sprintf("auto-test timed out after %s (command: %s)", timeout, command),
			ExitCode: -1,
		}
	}
	return res
}

// testOutcome captures the result of auto-running tests for one project.
type testOutcome struct {
	project    string
	command    string
	passed     bool
	rolledBack bool
	output     string
}

// testApprovals remembers, for one run, the user's answer to running each
// project's detected test command (keyed by project and command): the command
// to run, edited or not, or "" when they declined.
type testApprovals map[string]string

// runAutoTests runs each mutated project's test suite (when detected) and, on
// failure, optionally git-rollbacks the project to HEAD so the model redoes the
// work against a known-green state. It records outcomes as memory lessons.
//
// When the agent has an approval handler, running the project's test command
// requires user approval (once per project/command per run; YOLO mode approves
// immediately). This guarantees SpinUI never silently executes arbitrary scripts
// from an untrusted or cloned repository.
func (a *Agent) runAutoTests(ctx context.Context, projects map[string]bool, approvals testApprovals) []testOutcome {
	if !autoTestEnabled() || a.tools == nil || len(projects) == 0 {
		return nil
	}
	if ctx != nil && ctx.Err() != nil {
		return nil
	}

	var outcomes []testOutcome
	for project := range projects {
		if ctx != nil && ctx.Err() != nil {
			break
		}
		if project == "" || strings.HasPrefix(project, ".") {
			continue
		}
		command := detectTestCommand(a.tools, project)
		if command == "" {
			continue
		}

		if a.approval != nil {
			key := project + "\x00" + command
			approved, decided := approvals[key]
			if !decided {
				rawArgs, _ := json.Marshal(map[string]string{"command": command, "cwd": project})
				ok, modifiedArgs, err := a.approval(ctx, "run_command", string(rawArgs))
				approved = ""
				if err == nil && ok {
					approved = command
					if editedCmd, _ := extractRunCommandArgs(modifiedArgs); editedCmd != "" {
						approved = editedCmd
					}
				}
				if approvals != nil {
					approvals[key] = approved
				}
			}
			if approved == "" {
				continue
			}
			// The command as the user approved it, edits included, for every
			// auto-test this run.
			command = approved
		}

		res := runTestCommand(ctx, a.tools, project, command)
		if ctx != nil && ctx.Err() != nil {
			break
		}
		if isCommandSafetyBlock(res.Error) || suiteCouldNotRun(command, res) {
			// The suite never ran — a sandbox miss, a missing runner or an
			// empty suite is not a test failure, and must not wipe the turn's
			// edits.
			continue
		}
		outcome := testOutcome{
			project: project,
			command: command,
			passed:  res.ExitCode == 0 && res.Error == "",
		}
		if res.Error != "" {
			outcome.output = res.Error
		} else {
			outcome.output = res.Output
		}

		if !outcome.passed {
			outcome.rolledBack = rollbackFailedTest(a.tools, project)
			captureTestLesson(a.tools, project, command, false, outcome.rolledBack, outcome.output)
		} else {
			captureTestLesson(a.tools, project, command, true, false, "")
		}

		outcomes = append(outcomes, outcome)
	}
	return outcomes
}

// rollbackFailedTest puts a project back to its last commit after a failed
// test, when SPINUI_AUTO_ROLLBACK is on, and reports whether it did.
//
// Only a repository SpinUI created is reset. In the user's own repository
// SpinUI makes no commits, so its last commit is theirs: `reset --hard` and
// `clean -fd` there would wipe the whole task, earlier turns' changes and the
// user's own uncommitted work, not just the step that broke the tests. A
// folder the user opened from their machine is never reset either.
func rollbackFailedTest(reg *tools.Registry, project string) bool {
	if !autoRollbackEnabled() || reg == nil || reg.IsMounted(project) {
		return false
	}
	gitSvc := reg.Git()
	if gitSvc == nil {
		return false
	}
	// Rollback takes a filesystem path, not a project name. Passing the bare
	// name made git run against the server's own working directory, so the
	// rollback silently never happened — and on a name collision it would
	// have reset an unrelated folder.
	abs, err := reg.ProjectAbsPath(project)
	if err != nil || !gitSvc.OwnsRepo(abs) {
		return false
	}
	_, err = gitSvc.Rollback(abs, "HEAD")
	return err == nil
}

// captureTestLesson persists a test outcome to the active project's memory,
// ignoring errors so memory capture can never break the primary flow.
func captureTestLesson(reg *tools.Registry, project, command string, passed, rolledBack bool, output string) {
	kind := "test-failure"
	text := fmt.Sprintf("%s in project %q failed: %s", command, project, firstLine(output))
	if passed {
		kind = "build-command"
		text = fmt.Sprintf("%s in project %q passed", command, project)
	} else if rolledBack {
		text = fmt.Sprintf("%s in project %q failed and the project was rolled back to the last commit", command, project)
	}
	args, _ := json.Marshal(map[string]any{
		"kind": kind,
		"text": text,
		"tags": []string{"test", command, project},
	})
	_ = reg.Run("remember", string(args))
}

// formatTestFeedback renders test outcomes for the model's context, mirroring
// FormatLintFeedback. It returns "" when there are no failures to report.
func formatTestFeedback(outcomes []testOutcome) string {
	hasFailure := false
	for _, o := range outcomes {
		if !o.passed {
			hasFailure = true
			break
		}
	}
	if !hasFailure {
		return ""
	}

	var b strings.Builder
	b.WriteString("## Auto Test Results\n")
	b.WriteString("The following project(s) have failing tests that must be fixed:\n\n")
	for _, o := range outcomes {
		if o.passed {
			continue
		}
		b.WriteString(fmt.Sprintf("### %s — %s\n", o.project, o.command))
		if o.rolledBack {
			b.WriteString("Changes in this project were rolled back to the last commit so you can fix against a known-good state.\n\n")
		}
		if strings.TrimSpace(o.output) != "" {
			b.WriteString(fmt.Sprintf("```\n%s\n```\n\n", strings.TrimSpace(o.output)))
		}
	}
	b.WriteString("Fix the failing tests with edit_file / write_file, then re-run the test command to verify before continuing.\n")
	return b.String()
}

// injectTestFeedback runs auto-tests for the mutated projects, emits a
// test_failure event, and appends the corrective feedback to the message
// history. It returns the (possibly extended) message list.
func (a *Agent) injectTestFeedback(ctx context.Context, step int, emit func(Event) bool, messages []llm.Message, projects map[string]bool, approvals testApprovals) []llm.Message {
	outcomes := a.runAutoTests(ctx, projects, approvals)
	if len(outcomes) == 0 {
		return messages
	}

	for _, o := range outcomes {
		if o.passed {
			if !emit(Event{Type: "test", Step: step, Name: o.project, Content: o.command + " passed"}) {
				return messages
			}
			continue
		}
		output := strings.TrimSpace(o.output)
		if !emit(Event{Type: "test_failure", Step: step, Name: o.project, Content: o.command, Output: output, RolledBack: o.rolledBack}) {
			return messages
		}
	}

	if feedback := formatTestFeedback(outcomes); feedback != "" {
		messages = append(messages, llm.Message{
			Role:    "user",
			Content: feedback,
		})
	}
	return messages
}

// firstLine returns the first non-empty line of s, bounded to a sane length for
// memory lesson text.
func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			if len(line) > 200 {
				return line[:200]
			}
			return line
		}
	}
	return "(no output)"
}
