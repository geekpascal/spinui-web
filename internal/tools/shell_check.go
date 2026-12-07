package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The command checker reads a shell command before it runs and gives one of
// three answers:
//
//   - CommandRuns: it understood every part, and every path stays inside the
//     project.
//   - CommandAsks: it can't vouch for it (a program it doesn't know, a path
//     outside the project, inline code). The command runs once the user
//     allows it; YOLO mode (/auto, --yes) is that OK given up front.
//   - CommandBlocked: it never runs (sudo, shutting the computer down,
//     deleting the whole project or home folder, formatting a disk).
//
// It is a guard rail, not a sandbox: a script the agent wrote can do anything
// once it runs. That is why commands also go through the user's approval.
// Its job is to let everyday shell through (loops, if, $( … ), pipes), ask
// about anything it can't follow, and never run the few commands that do
// lasting damage.

// CommandVerdict is the checker's answer for one command.
type CommandVerdict int

const (
	// CommandRuns: nothing in the command needs the user's attention.
	CommandRuns CommandVerdict = iota
	// CommandAsks: it runs only after the user allows it.
	CommandAsks
	// CommandBlocked: it never runs.
	CommandBlocked
)

// CommandCheck is the checker's answer and, unless it runs, why.
type CommandCheck struct {
	Verdict CommandVerdict
	// Reason says what the checker couldn't vouch for, written for the
	// approval card after "SpinUI asks because": "it uses brew, which SpinUI
	// can't check".
	Reason string
}

type approvedCommandKey struct{}

// WithApprovedCommand records that the user allowed command, so run_command
// runs it even when the checker asks about it. Blocked commands still never
// run.
func WithApprovedCommand(ctx context.Context, command string) context.Context {
	return context.WithValue(ctx, approvedCommandKey{}, strings.TrimSpace(command))
}

func commandApproved(ctx context.Context, command string) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(approvedCommandKey{}).(string)
	return v != "" && v == strings.TrimSpace(command)
}

// CheckRunCommand is what the checker makes of a run_command call.
func (r *Registry) CheckRunCommand(argsJSON string) CommandCheck {
	args := parseArgs(argsJSON)
	command, _ := args["command"].(string)
	cwd, _ := args["cwd"].(string)
	return r.CheckCommand(command, cwd)
}

// CheckCommand is what the checker makes of command, run in cwd (relative to
// the workspace; empty means the open project).
func (r *Registry) CheckCommand(command, cwd string) CommandCheck {
	command, cwd = commandSetup(r.workspace, command, cwd, r.ActiveProjectName())
	_, check, err := checkShellCommand(r.workspace, command, cwd)
	if err != nil {
		return CommandCheck{Verdict: CommandBlocked, Reason: err.Error()}
	}
	return check
}

// commandSetup picks the folder a command runs in (the open project unless
// cwd says otherwise) and drops a leading cd into that same folder.
func commandSetup(ws *Workspace, command, cwdRel, defaultProject string) (string, string) {
	command = strings.TrimSpace(command)
	if strings.TrimSpace(cwdRel) == "" && strings.TrimSpace(defaultProject) != "" && ws.ProjectExists(defaultProject) {
		cwdRel = defaultProject
	}
	return stripRedundantCd(command, cwdRel), cwdRel
}

// validateShellCommand returns the folder command runs in, or why it can't
// run without the user's OK.
func validateShellCommand(ws *Workspace, command, cwdRel string) (string, error) {
	return validateShellCommandFor(ws, command, cwdRel, false)
}

// validateShellCommandFor is validateShellCommand for a command the user may
// already have allowed: an allowed command runs unless it is blocked.
func validateShellCommandFor(ws *Workspace, command, cwdRel string, allowed bool) (string, error) {
	cwdAbs, check, err := checkShellCommand(ws, command, cwdRel)
	if err != nil {
		return "", err
	}
	switch check.Verdict {
	case CommandBlocked:
		return "", fmt.Errorf("command not allowed for safety: %s", check.Reason)
	case CommandAsks:
		if !allowed {
			return "", fmt.Errorf("command not allowed for safety: %s, and the user hasn't allowed it", check.Reason)
		}
	}
	return cwdAbs, nil
}

// checkShellCommand resolves the folder command runs in and checks it.
func checkShellCommand(ws *Workspace, command, cwdRel string) (string, CommandCheck, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", CommandCheck{}, fmt.Errorf("command is required")
	}
	cwdAbs, err := resolveCommandCwd(ws, cwdRel)
	if err != nil {
		return "", CommandCheck{}, err
	}
	if reason := blockedCommandReason(command); reason != "" {
		return cwdAbs, CommandCheck{Verdict: CommandBlocked, Reason: reason}, nil
	}
	c := &shellChecker{ws: ws, cwd: cwdAbs, funcs: map[string]bool{}}
	c.checkScript(command)
	switch {
	case c.blocked != "":
		return cwdAbs, CommandCheck{Verdict: CommandBlocked, Reason: c.blocked}, nil
	case c.ask != "":
		return cwdAbs, CommandCheck{Verdict: CommandAsks, Reason: c.ask}, nil
	}
	return cwdAbs, CommandCheck{Verdict: CommandRuns}, nil
}

// ── Never run ────────────────────────────────────────────────────────────────

var (
	// blockedProgramRe finds a blocked program where a command starts: at the
	// beginning of a line, or after ; & | ( { a backtick or $(. The checker
	// also blocks them by name; this catches them in commands it can't parse.
	blockedProgramRe = regexp.MustCompile(`(?im)(?:^|[;&|({` + "`" + `]|\$\()\s*(sudo|doas|pkexec|shutdown|reboot|halt|poweroff|mkfs(?:\.[a-z0-9]+)?)(?:\s|$|;|&|\|)`)

	// destructiveDeleteRe is rm/rmdir/del with any flags aimed at the whole
	// project, its parent, the machine or the home folder: . .. * / ~ $HOME
	// $PWD. Targeted deletes (rm -rf dist) run.
	destructiveDeleteRe = regexp.MustCompile(`(?i)(?:^|[\s;&|(])(?:rm|rmdir|del|erase|rd)\s+(?:[-/][a-z-]+\s+)*['"]?(?:\.{1,2}[/\\]?\*?|\*(?:\.\*)?|/\*?|~[/\\]?\*?|\$home[/\\]?|\$\{home\}[/\\]?|\$pwd[/\\]?|\$\{pwd\}[/\\]?|\$\(\s*pwd\s*\)[/\\]?|` + "`pwd`" + `)['"]?(?:\s|;|&|\||$)`)

	formatDriveRe = regexp.MustCompile(`(?i)(?:^|[;&|(\s])format(?:\.com)?\s+[a-z]:`)
)

// blockedCommandReason says why command must never run, or "".
func blockedCommandReason(command string) string {
	if m := blockedProgramRe.FindStringSubmatch(command); m != nil {
		return blockedProgramReason(strings.ToLower(m[1]), nil)
	}
	if destructiveDeleteRe.MatchString(command) {
		return "it would delete the whole project, its parent folder or your home folder"
	}
	if formatDriveRe.MatchString(command) {
		return "it would format a disk"
	}
	return ""
}

// blockedProgramReason says why running name with args is never allowed.
func blockedProgramReason(name string, args []string) string {
	switch name {
	case "sudo", "doas", "su", "pkexec", "runas":
		return name + " runs commands as an administrator, which SpinUI never does"
	case "shutdown", "reboot", "halt", "poweroff":
		return "it would shut down or restart the computer"
	case "format":
		for _, a := range args {
			if len(a) == 2 && a[1] == ':' {
				return "it would format a disk"
			}
		}
	case "diskutil":
		if len(args) > 0 {
			sub := strings.ToLower(unquoteWord(args[0]))
			if strings.HasPrefix(sub, "erase") || sub == "partitiondisk" || sub == "zerodisk" || sub == "randomdisk" || sub == "secureerase" {
				return "it would erase a disk"
			}
		}
	case "dd":
		for _, a := range args {
			if strings.HasPrefix(strings.ToLower(unquoteWord(a)), "of=/dev/") {
				return "it would overwrite a disk"
			}
		}
	}
	if strings.HasPrefix(name, "mkfs") {
		return "it would format a disk"
	}
	return ""
}

// ── What runs without asking ─────────────────────────────────────────────────

var (
	// allowedPrograms work on the project's files, and every argument that
	// looks like a path is still checked.
	allowedPrograms = setOf(
		// Runtimes, package managers and build tools
		"go", "gofmt", "goimports", "golangci-lint", "staticcheck", "govulncheck",
		"npm", "npx", "node", "yarn", "pnpm", "bun", "bunx", "deno", "corepack",
		"python", "python3", "pip", "pip3", "py", "pytest", "tox", "nox", "poetry", "uv", "uvx",
		"pipenv", "pipx", "hatch", "pdm", "coverage",
		"ruff", "black", "isort", "mypy", "flake8", "pylint", "pyright", "pre-commit",
		"tsc", "tsx", "ts-node", "eslint", "prettier", "biome", "vitest", "jest", "mocha",
		"vite", "next", "nuxt", "astro", "webpack", "rollup", "esbuild", "parcel", "turbo", "nx", "lerna", "nodemon",
		"cargo", "rustc", "rustfmt", "dotnet",
		"java", "javac", "jar", "gradle", "gradlew", "mvn", "mvnw", "kotlin", "kotlinc", "scala", "scalac", "sbt",
		"ruby", "gem", "bundle", "bundler", "rake", "rails", "rspec", "rubocop",
		"php", "composer", "phpunit",
		"perl", "lua", "luajit", "julia", "rscript", "r",
		"swift", "swiftc", "flutter", "dart", "zig", "elixir", "mix", "ghc", "runghc", "cabal", "stack", "dune", "nim",
		"make", "cmake", "ninja", "meson", "just", "gcc", "g++", "cc", "c++", "clang", "clang++",
		// Files and text
		"pwd", "dir", "ls", "type", "cat", "tac", "more", "head", "tail", "tree", "stat", "file",
		"findstr", "grep", "egrep", "fgrep", "rg", "find", "where", "which", "whereis",
		"wc", "sort", "uniq", "cut", "tr", "tee", "paste", "nl", "column", "rev", "fold", "fmt",
		"expand", "unexpand", "split", "join", "comm", "diff", "cmp", "patch",
		"jq", "awk", "sed", "xxd", "od", "hexdump", "strings", "iconv", "base64", "base32",
		"md5", "md5sum", "shasum", "sha1sum", "sha224sum", "sha256sum", "sha384sum", "sha512sum", "cksum",
		"mkdir", "md", "touch", "rm", "rmdir", "del", "erase", "unlink", "truncate",
		"cp", "copy", "xcopy", "robocopy", "rsync", "mv", "move", "rename", "ln", "chmod", "install",
		"tar", "zip", "unzip", "gzip", "gunzip", "zcat", "bzip2", "bunzip2", "bzcat", "xz", "unxz", "xzcat", "zstd", "unzstd",
		"basename", "dirname", "realpath", "readlink", "mktemp",
		// Information, time and processes
		"date", "cal", "sleep", "seq", "yes", "expr", "bc", "du", "df", "uname", "arch", "nproc", "getconf",
		"sw_vers", "uptime", "locale", "printenv", "clear", "tput",
		"ps", "pgrep", "pkill", "kill", "killall", "lsof",
		// Version control and network
		"git", "curl", "wget",
	)

	// shellBuiltins change only the shell's own state.
	shellBuiltins = setOf(
		"true", "false", ":", "export", "unset", "set", "shift", "read", "local", "readonly",
		"declare", "typeset", "exit", "return", "break", "continue", "wait", "hash", "umask",
		"getopts", "let", "shopt", "popd", "dirs", "jobs", "fg", "bg", "disown", "ulimit", "alias", "unalias",
	)

	// testPrograms only compare values or look at whether files exist.
	testPrograms = setOf("test", "[", "[[", "((")

	// wrapperPrograms run another command given after their own options.
	wrapperPrograms = setOf("env", "time", "timeout", "nohup", "nice", "command", "exec", "builtin", "xargs", "stdbuf")

	shellInterpreters = setOf("sh", "bash", "zsh", "dash", "ksh", "fish", "cmd", "powershell", "pwsh")

	// interpreters run a script file, or code given another way: inline,
	// from their input, or typed into a prompt.
	interpreters = setOf("python", "python3", "py", "node", "bun", "deno", "ruby", "php", "perl", "lua", "luajit", "julia", "r", "rscript", "elixir")

	// inlineCodeFlags make a runtime run code written into the command line.
	inlineCodeFlags = map[string][]string{
		"node":    {"-e", "--eval", "-p", "--print"},
		"deno":    {"eval"},
		"bun":     {"-e", "--eval", "-p", "--print"},
		"python":  {"-c"},
		"python3": {"-c"},
		"py":      {"-c"},
		"ruby":    {"-e"},
		"php":     {"-r", "-a"},
		"perl":    {"-e", "-E"},
		"lua":     {"-e"},
		"luajit":  {"-e"},
		"julia":   {"-e", "--eval", "-E", "--print"},
		"rscript": {"-e"},
		"r":       {"-e"},
		"elixir":  {"-e", "--eval"},
	}

	deletePrograms = setOf("rm", "rmdir", "del", "erase", "rd", "unlink")

	// readOnlyPrograms may read files inside .git.
	readOnlyPrograms = setOf(
		"cat", "type", "more", "head", "tail", "ls", "dir", "grep", "rg", "findstr", "wc", "stat", "file", "tree",
		"sort", "uniq", "jq", "which", "where", "diff", "cmp", "du", "od", "xxd", "hexdump",
	)

	// patternFirstPrograms take a pattern or expression before any file, so
	// the first operand is not a path.
	patternFirstPrograms = setOf("grep", "egrep", "fgrep", "rg", "findstr", "sed", "awk", "jq")

	shellOpeners = setOf("if", "then", "else", "elif", "while", "until", "do", "!", "{")

	// gitConfigExecKey matches git settings whose value is a command git runs
	// later, from SpinUI's own git calls, outside any approval.
	gitConfigExecKey = regexp.MustCompile(`(?i)(fsmonitor|hookspath|sshcommand|askpass|editor|pager|helper|alias\.|external|textconv|filter\.|gpg\.program|core\.gitproxy|uploadpack|receivepack)`)

	assignmentRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:\[[^\]]*\])?\+?=`)
	funcDefRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.:-]*\(\)$`)
	heredocRe    = regexp.MustCompile(`<<(-?)[ \t]*(?:'([^'\n]+)'|"([^"\n]+)"|(\\?)([A-Za-z_][A-Za-z0-9_.-]*))`)
)

func setOf(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

// subPlaceholder stands in for a $( … ) once its command has been checked.
const subPlaceholder = "$__spinui_sub__"

// maxShellDepth bounds how deeply $( … ), sh -c and eval may nest.
const maxShellDepth = 6

// ── The checker ──────────────────────────────────────────────────────────────

type shellChecker struct {
	ws  *Workspace
	cwd string // follows cd from one command to the next

	depth     int
	strict    bool // inside $( … ): what echo prints may become a path
	caseDepth int
	funcs     map[string]bool // shell functions the command defines

	ask     string // the first thing that needs the user's OK
	blocked string // the first thing that must never run
}

func (c *shellChecker) needOK(format string, args ...any) {
	if c.ask == "" {
		c.ask = fmt.Sprintf(format, args...)
	}
}

func (c *shellChecker) block(reason string) {
	if c.blocked == "" {
		c.blocked = reason
	}
}

func (c *shellChecker) child(strict bool) *shellChecker {
	return &shellChecker{ws: c.ws, cwd: c.cwd, depth: c.depth + 1, strict: c.strict || strict, funcs: c.funcs}
}

func (c *shellChecker) merge(o *shellChecker) {
	if o.blocked != "" {
		c.block(o.blocked)
	}
	if o.ask != "" {
		c.needOK("%s", o.ask)
	}
}

// checkScript checks a command line: commands joined by ; && || & or new
// lines, with pipes, loops, here-documents and command substitutions.
func (c *shellChecker) checkScript(script string) {
	if c.depth > maxShellDepth {
		c.needOK("it nests commands too deeply to follow")
		return
	}
	script, ok, bodyRuns := stripHeredocBodies(script)
	if !ok {
		c.needOK("it isn't clear where its here-document ends")
		return
	}
	if bodyRuns {
		c.needOK("its here-document runs commands")
	}
	outer, subs, ok := liftSubstitutions(script)
	if !ok {
		c.needOK("its quotes or brackets don't close")
		return
	}
	for _, sub := range subs {
		inner := c.child(true)
		inner.checkScript(sub)
		c.merge(inner)
	}
	for _, segment := range splitCommandChain(outer) {
		for _, stage := range splitOutsideQuotes(segment, "|") {
			c.checkStage(stage)
		}
	}
}

// checkStage checks one command of a pipeline, with its redirections.
func (c *shellChecker) checkStage(stage string) {
	stage = strings.TrimSpace(stage)
	if stage == "" {
		return
	}
	for _, target := range redirectionTargets(stage) {
		c.checkWriteTarget(target)
	}
	words := c.takeInputRedirections(splitShellFields(stripRedirections(stage)))
	if c.caseDepth > 0 && len(words) > 0 && isCasePattern(words[0]) {
		words = words[1:]
	}
	words = trimGroupingWords(words)
	for len(words) > 0 && shellOpeners[words[0]] {
		words = trimGroupingWords(words[1:])
	}
	if len(words) == 0 {
		return
	}

	switch words[0] {
	case "fi", "done", "}":
		return
	case "esac":
		if c.caseDepth > 0 {
			c.caseDepth--
		}
		return
	case "for", "select":
		c.checkFor(words[1:])
		return
	case "case":
		c.caseDepth++
		for i, w := range words {
			if w == "in" {
				rest := words[i+1:]
				if len(rest) > 0 && isCasePattern(rest[0]) {
					rest = rest[1:]
				}
				if len(rest) > 0 {
					c.checkWords(rest)
				}
				break
			}
		}
		return
	case "function":
		if len(words) > 1 {
			c.funcs[strings.TrimSuffix(words[1], "()")] = true
		}
		words = trimGroupingWords(words[min(2, len(words)):])
		for len(words) > 0 && words[0] == "{" {
			words = words[1:]
		}
	}
	if len(words) > 0 && funcDefRe.MatchString(words[0]) {
		c.funcs[strings.TrimSuffix(words[0], "()")] = true
		words = trimGroupingWords(words[1:])
		for len(words) > 0 && words[0] == "{" {
			words = words[1:]
		}
	}
	if len(words) > 0 {
		c.checkWords(words)
	}
}

// checkFor checks "for NAME in WORDS": the words may be paths. A cmd.exe
// style "for %f in (…) do command" carries its command in the same line.
func (c *shellChecker) checkFor(words []string) {
	if len(words) > 0 {
		words = words[1:] // the loop variable
	}
	if len(words) > 0 && words[0] == "in" {
		words = words[1:]
	}
	for i, w := range words {
		if strings.EqualFold(w, "do") {
			if rest := words[i+1:]; len(rest) > 0 {
				c.checkWords(rest)
			}
			return
		}
		c.checkValue(strings.Trim(w, "()"))
	}
}

// checkWords checks a simple command: optional NAME=value assignments, the
// program, and its arguments.
func (c *shellChecker) checkWords(words []string) {
	for len(words) > 0 && assignmentRe.MatchString(unquoteWord(words[0])) {
		c.checkValue(assignmentValue(words[0]))
		words = words[1:]
	}
	if len(words) == 0 {
		return
	}
	raw := unquoteWord(words[0])
	name := programName(raw)
	args := words[1:]

	if reason := blockedProgramReason(name, args); reason != "" {
		c.block(reason)
		return
	}

	switch {
	case name == "echo" || name == "printf":
		if c.strict {
			c.checkArgs(name, args, false)
		}
		return
	case name == "cd" || name == "pushd":
		c.checkCd(args)
		return
	case testPrograms[name]:
		return
	case shellBuiltins[name]:
		for _, a := range args {
			if assignmentRe.MatchString(unquoteWord(a)) {
				c.checkValue(assignmentValue(a))
			}
		}
		return
	case c.funcs[raw]:
		c.checkArgs(name, args, false)
		return
	case wrapperPrograms[name]:
		rest, ok := c.unwrap(name, args)
		if !ok {
			c.needOK("it isn't clear what %s runs", name)
			return
		}
		if len(rest) > 0 {
			c.checkWords(rest)
		}
		return
	case shellInterpreters[name]:
		c.checkShell(name, args)
		return
	case name == "source" || name == ".":
		if len(args) == 0 {
			c.needOK("%s needs a script file", name)
			return
		}
		c.checkArgs(name, args[:1], false)
		return
	case name == "eval" || name == "trap":
		script := args
		if name == "trap" && len(args) > 0 {
			script = args[:1]
		}
		parts := make([]string, len(script))
		for i, a := range script {
			parts[i] = shellWordValue(a)
		}
		inner := c.child(false)
		inner.checkScript(strings.Join(parts, " "))
		c.merge(inner)
		return
	}

	if reason := inlineCodeReason(name, args); reason != "" {
		c.needOK("%s", reason)
		return
	}
	if name == "find" {
		c.checkFindExec(args)
	}
	if name == "git" {
		if reason := gitSettingReason(args); reason != "" {
			c.needOK("%s", reason)
			return
		}
	}
	if deletePrograms[name] {
		for _, a := range args {
			if v := unquoteWord(a); !strings.HasPrefix(v, "-") && strings.Contains(v, "$") {
				c.needOK("it deletes a path that's only known when it runs: %s", v)
				return
			}
		}
	}
	c.checkArgs(name, args, patternFirstPrograms[name])

	if allowedPrograms[name] || c.projectProgram(raw) {
		return
	}
	if strings.Contains(raw, subPlaceholder) || strings.HasPrefix(raw, "$") {
		c.needOK("the program it runs is only known when it runs")
		return
	}
	c.needOK("it uses %s, which SpinUI can't check", name)
}

// checkArgs checks every argument that could be a path. When skipPattern is
// set, the first operand is a pattern (grep, sed, awk), not a file.
func (c *shellChecker) checkArgs(name string, args []string, skipPattern bool) {
	for i := 0; i < len(args); i++ {
		arg := unquoteWord(args[i])
		if arg == "" {
			continue
		}
		if skipPattern && !strings.HasPrefix(arg, "-") {
			skipPattern = false
			continue
		}
		if skipPattern && (arg == "-e" || arg == "--regexp" || arg == "-f") {
			i++ // the flag's value is the pattern
			skipPattern = false
			continue
		}
		// --out=/abs/path, -I/usr/include
		value := arg
		if eq := strings.Index(arg, "="); eq > 0 && strings.HasPrefix(arg, "-") {
			value = arg[eq+1:]
		}
		if err := checkPathLikeArg(c.ws, value, c.cwd); err != nil {
			c.needOK("it reaches outside the project: %s", value)
			return
		}
		if isGitInternal(value) && !readOnlyPrograms[name] && name != "git" {
			c.needOK("it changes files inside .git: %s", value)
			return
		}
	}
}

// checkValue checks a value that may end up used as a path: an assignment, a
// for-loop word.
func (c *shellChecker) checkValue(v string) {
	v = unquoteWord(v)
	if v == "" {
		return
	}
	if err := checkPathLikeArg(c.ws, v, c.cwd); err != nil {
		c.needOK("it reaches outside the project: %s", v)
	}
}

func (c *shellChecker) checkWriteTarget(target string) {
	target = strings.TrimSpace(target)
	if target == "" || strings.HasPrefix(target, "&") || isDeviceTarget(target) {
		return
	}
	if isGitInternal(target) {
		c.needOK("it writes inside .git: %s", target)
		return
	}
	if err := checkPathLikeArg(c.ws, target, c.cwd); err != nil {
		c.needOK("it writes outside the project: %s", target)
	}
}

func isDeviceTarget(t string) bool {
	switch strings.ToLower(t) {
	case "/dev/null", "/dev/stdout", "/dev/stderr", "/dev/tty", "nul":
		return true
	}
	return false
}

// takeInputRedirections removes "< file" (checking the file), here-strings
// and here-document markers from a command's words.
func (c *shellChecker) takeInputRedirections(words []string) []string {
	out := make([]string, 0, len(words))
	for i := 0; i < len(words); i++ {
		w := words[i]
		switch {
		case strings.HasPrefix(w, "<<"):
			if w == "<<" || w == "<<-" || w == "<<<" {
				i++
			}
		case w == "<":
			if i+1 < len(words) {
				c.checkReadPath(words[i+1])
				i++
			}
		case strings.HasPrefix(w, "<") && !strings.HasPrefix(w, "<&"):
			c.checkReadPath(w[1:])
		default:
			out = append(out, w)
		}
	}
	return out
}

func (c *shellChecker) checkReadPath(p string) {
	p = unquoteWord(p)
	if p == "" {
		return
	}
	if err := checkPathLikeArg(c.ws, p, c.cwd); err != nil {
		c.needOK("it reads outside the project: %s", p)
	}
}

func (c *shellChecker) checkCd(args []string) {
	if len(args) == 0 {
		c.needOK("cd with no folder goes to your home folder")
		return
	}
	idx := 0
	if len(args) > 1 && strings.EqualFold(args[0], "/d") {
		idx = 1
	}
	target := unquoteWord(args[idx])
	if target == "" || target == "-" {
		return
	}
	next, err := resolvePathWithinCwd(c.ws, target, c.cwd)
	if err != nil {
		c.needOK("it goes outside the project: %s", target)
		return
	}
	c.cwd = next
}

// unwrap returns the command a wrapper (env, time, xargs, …) runs. ok is
// false when the wrapper takes its command in a form the checker can't read.
func (c *shellChecker) unwrap(name string, args []string) (rest []string, ok bool) {
	// Options that take a separate value, per wrapper.
	valueFlags := map[string][]string{
		"env":     {"-u", "--unset", "-C", "--chdir"},
		"nice":    {"-n", "--adjustment"},
		"timeout": {"-s", "--signal", "-k", "--kill-after"},
		"exec":    {"-a"},
		"xargs":   {"-I", "-n", "-L", "-P", "-d", "-E", "-s", "-a", "--arg-file", "--delimiter", "--max-args", "--max-procs", "--max-lines", "--replace", "--eof"},
		"stdbuf":  {"-i", "-o", "-e", "--input", "--output", "--error"},
	}[name]
	takesValue := func(a string) bool {
		for _, f := range valueFlags {
			if a == f {
				return true
			}
		}
		return false
	}

	i := 0
	for i < len(args) {
		a := unquoteWord(args[i])
		switch {
		case name == "env" && (a == "-S" || strings.HasPrefix(a, "--split-string")):
			return nil, false
		case name == "env" && (a == "-C" || a == "--chdir") && i+1 < len(args):
			c.checkCd(args[i+1 : i+2])
			i += 2
		case name == "command" && (a == "-v" || a == "-V"):
			return nil, true // only looks the program up
		case a == "--":
			i++
			return args[i:], true
		case strings.HasPrefix(a, "-") && len(a) > 1:
			if takesValue(a) {
				i++
			}
			i++
		case name == "env" && assignmentRe.MatchString(a):
			c.checkValue(assignmentValue(a))
			i++
		default:
			if name == "timeout" {
				i++ // the duration
			}
			if i > len(args) {
				return nil, true
			}
			return args[i:], true
		}
	}
	return nil, true
}

// checkShell checks a shell started by the command: the code given with -c
// is checked like any other command; a script file must be in the project.
func (c *shellChecker) checkShell(name string, args []string) {
	switch name {
	case "powershell", "pwsh":
		for i, a := range args {
			if v := unquoteWord(a); strings.EqualFold(v, "-file") || strings.EqualFold(v, "-f") {
				if i+1 < len(args) {
					c.checkArgs(name, args[i+1:], false)
				}
				return
			}
		}
		c.needOK("%s runs PowerShell code SpinUI can't read (a .ps1 script run with -File can be checked)", name)
		return
	case "cmd":
		for i, a := range args {
			if v := unquoteWord(a); strings.EqualFold(v, "/c") || strings.EqualFold(v, "/s/c") {
				parts := make([]string, 0, len(args)-i-1)
				for _, p := range args[i+1:] {
					parts = append(parts, shellWordValue(p))
				}
				inner := c.child(false)
				inner.checkScript(strings.Join(parts, " "))
				c.merge(inner)
				return
			}
		}
		c.needOK("cmd starts a Windows shell that runs whatever it reads")
		return
	}

	for i := 0; i < len(args); i++ {
		a := unquoteWord(args[i])
		switch {
		case a == "--":
			continue
		case a == "--version" || a == "--help":
			return
		case a == "-o" || a == "+o" || a == "-O" || a == "+O":
			i++ // an option name
		case strings.HasPrefix(a, "--"):
			continue // --norc, --login, --posix
		case (strings.HasPrefix(a, "-") || strings.HasPrefix(a, "+")) && len(a) > 1:
			flags := a[1:]
			if strings.ContainsRune(flags, 'c') {
				if i+1 >= len(args) {
					c.needOK("%s -c has no command", name)
					return
				}
				inner := c.child(false)
				inner.checkScript(shellWordValue(args[i+1]))
				c.merge(inner)
				return
			}
			if strings.ContainsRune(flags, 's') || strings.ContainsRune(flags, 'i') {
				c.needOK("%s -%s runs whatever it reads from its input", name, flags)
				return
			}
		default:
			// A script file, then its arguments.
			c.checkArgs(name, args[i:], false)
			return
		}
	}
	c.needOK("%s with no script runs whatever it reads from its input", name)
}

// checkFindExec checks the commands find runs with -exec, -execdir, -ok and
// -okdir.
func (c *shellChecker) checkFindExec(args []string) {
	for i := 0; i < len(args); i++ {
		switch unquoteWord(args[i]) {
		case "-exec", "-execdir", "-ok", "-okdir":
			end := i + 1
			for end < len(args) {
				v := unquoteWord(args[end])
				if v == ";" || v == `\;` || v == "+" || v == `\` {
					break
				}
				end++
			}
			if end > i+1 {
				c.checkWords(args[i+1 : end])
			}
			i = end
		}
	}
}

// projectProgram reports whether raw names a program file inside the
// project, like ./bin/app or node_modules/.bin/vite. Running one is no
// different from running a script the agent wrote.
func (c *shellChecker) projectProgram(raw string) bool {
	if !strings.ContainsAny(raw, `/\`) || strings.Contains(raw, "$") {
		return false
	}
	_, err := resolvePathWithinCwd(c.ws, raw, c.cwd)
	return err == nil
}

// inlineCodeReason says why name with args runs code SpinUI can't read:
// inline code, code read from its input, or an interactive prompt.
func inlineCodeReason(name string, args []string) string {
	if !interpreters[name] {
		return ""
	}
	if len(args) == 0 {
		return fmt.Sprintf("%s with no script runs whatever it reads from its input", name)
	}
	for _, raw := range args {
		a := unquoteWord(raw)
		for _, flag := range inlineCodeFlags[name] {
			if a == flag || strings.HasPrefix(a, flag+"=") {
				return fmt.Sprintf("it runs code written into the command (%s %s)", name, flag)
			}
		}
		if name == "perl" && len(a) > 2 && a[0] == '-' && isLetters(a[1:]) && strings.ContainsAny(a[1:], "eE") {
			return fmt.Sprintf("it runs code written into the command (%s %s)", name, a)
		}
		if a == "-" {
			return fmt.Sprintf("%s - runs whatever it reads from its input", name)
		}
	}
	return ""
}

func isLetters(s string) bool {
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return s != ""
}

// gitSettingReason says why a git command changes settings that make git run
// a program later, from SpinUI's own git calls, outside any approval.
func gitSettingReason(args []string) string {
	plain := make([]string, len(args))
	for i, a := range args {
		plain[i] = unquoteWord(a)
	}
	for i, a := range plain {
		if a == "-c" || strings.HasPrefix(a, "--config-env") {
			return "git -c changes a setting for this one command"
		}
		if a == "config" {
			rest := strings.Join(plain[i+1:], " ")
			if strings.Contains(rest, "--global") || strings.Contains(rest, "--system") {
				return "it changes git settings outside this project"
			}
			if gitConfigExecKey.MatchString(rest) {
				return "it changes a git setting that runs a program"
			}
		}
	}
	return ""
}

// ── Shell syntax helpers ─────────────────────────────────────────────────────

// programName is the program a command word runs: "go" for go, ./go or
// C:\Go\bin\go.exe.
func programName(raw string) string {
	name := strings.ToLower(filepath.Base(strings.ReplaceAll(raw, `\`, "/")))
	for _, ext := range []string{".exe", ".cmd", ".bat"} {
		name = strings.TrimSuffix(name, ext)
	}
	return name
}

// unquoteWord strips the quotes around a word: "a b" and 'a b' are a b.
func unquoteWord(w string) string {
	return strings.Trim(w, `"'`)
}

// shellWordValue is what a shell passes on for one quoted word: the code in
// sh -c "…", unescaped the way double quotes unescape it.
func shellWordValue(w string) string {
	if len(w) >= 2 && w[0] == '\'' && w[len(w)-1] == '\'' {
		return w[1 : len(w)-1]
	}
	if len(w) >= 2 && w[0] == '"' && w[len(w)-1] == '"' {
		r := strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\$`, `$`, "\\`", "`")
		return r.Replace(w[1 : len(w)-1])
	}
	return unquoteWord(w)
}

func assignmentValue(word string) string {
	w := unquoteWord(word)
	if eq := strings.Index(w, "="); eq >= 0 {
		return w[eq+1:]
	}
	return ""
}

func isCasePattern(w string) bool {
	return strings.HasSuffix(w, ")") && !strings.Contains(w, "$") && strings.Count(w, "(") < strings.Count(w, ")")
}

// trimGroupingWords drops the ( { ) } that group commands, keeping the
// command inside: "(cd x" → "cd x", "make)" → "make".
func trimGroupingWords(words []string) []string {
	for len(words) > 0 {
		first := words[0]
		switch {
		case first == "{" || first == "(":
			words = words[1:]
			continue
		case strings.HasPrefix(first, "(") && !strings.HasPrefix(first, "(("):
			words = append([]string{first[1:]}, words[1:]...)
			continue
		}
		break
	}
	for len(words) > 0 {
		last := words[len(words)-1]
		switch {
		case last == "}" || last == ")":
			words = words[:len(words)-1]
			continue
		case strings.HasSuffix(last, ")") && unbalancedClose(words):
			words = append(append([]string{}, words[:len(words)-1]...), last[:len(last)-1])
			continue
		}
		break
	}
	return words
}

// unbalancedClose reports whether words close more brackets than they open,
// ignoring brackets in quotes.
func unbalancedClose(words []string) bool {
	depth := 0
	for _, w := range words {
		inSingle, inDouble := false, false
		for i := 0; i < len(w); i++ {
			switch ch := w[i]; {
			case ch == '\'' && !inDouble:
				inSingle = !inSingle
			case ch == '"' && !inSingle:
				inDouble = !inDouble
			case inSingle || inDouble:
			case ch == '(':
				depth++
			case ch == ')':
				depth--
			}
		}
	}
	return depth < 0
}

// liftSubstitutions takes out every $( … ), ` … `, <( … ) and >( … ), the
// commands a shell runs to build another command's words, and puts a
// placeholder in their place. Arithmetic $(( … )) is dropped the same way,
// and any command inside it is returned too. ok is false when quotes or
// brackets don't close.
func liftSubstitutions(s string) (outer string, subs []string, ok bool) {
	var b strings.Builder
	inSingle, inDouble := false, false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inSingle {
			b.WriteByte(ch)
			if ch == '\'' {
				inSingle = false
			}
			continue
		}
		switch {
		case ch == '\\' && i+1 < len(s):
			b.WriteByte(ch)
			b.WriteByte(s[i+1])
			i++
		case ch == '\'' && !inDouble:
			inSingle = true
			b.WriteByte(ch)
		case ch == '"':
			inDouble = !inDouble
			b.WriteByte(ch)
		case ch == '$' && strings.HasPrefix(s[i:], "$(("):
			end := matchClose(s, i+1)
			if end < 0 {
				return "", nil, false
			}
			if s[end-1] == ')' && end-1 > i+2 {
				_, inner, ok := liftSubstitutions(s[i+3 : end-1])
				if !ok {
					return "", nil, false
				}
				subs = append(subs, inner...)
				b.WriteString("0")
			} else {
				subs = append(subs, s[i+2:end])
				b.WriteString(subPlaceholder)
			}
			i = end
		case (ch == '$' || ((ch == '<' || ch == '>') && !inDouble)) && i+1 < len(s) && s[i+1] == '(':
			end := matchClose(s, i+1)
			if end < 0 {
				return "", nil, false
			}
			subs = append(subs, s[i+2:end])
			b.WriteString(subPlaceholder)
			i = end
		case ch == '`':
			j := i + 1
			for j < len(s) && s[j] != '`' {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(s) {
				return "", nil, false
			}
			subs = append(subs, strings.ReplaceAll(s[i+1:j], "\\`", "`"))
			b.WriteString(subPlaceholder)
			i = j
		default:
			b.WriteByte(ch)
		}
	}
	if inSingle || inDouble {
		return "", nil, false
	}
	return b.String(), subs, true
}

// matchClose returns the index of the ) that closes the ( at open, or -1.
func matchClose(s string, open int) int {
	depth := 0
	inSingle, inDouble := false, false
	for i := open; i < len(s); i++ {
		ch := s[i]
		switch {
		case inSingle:
			if ch == '\'' {
				inSingle = false
			}
		case ch == '\\':
			i++
		case inDouble:
			if ch == '"' {
				inDouble = false
			}
		case ch == '\'':
			inSingle = true
		case ch == '"':
			inDouble = true
		case ch == '(':
			depth++
		case ch == ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// stripHeredocBodies removes the text of here-documents (cat <<EOF … EOF),
// which is data, not commands. ok is false when a here-document never ends.
// runsCommands is set when an unquoted here-document holds $( … ) or
// backticks, which the shell runs while building the text.
func stripHeredocBodies(script string) (out string, ok, runsCommands bool) {
	if !strings.Contains(script, "<<") {
		return script, true, false
	}
	type pending struct {
		delim  string
		quoted bool
	}
	var queue []pending
	var keep []string
	for _, line := range strings.Split(script, "\n") {
		if len(queue) > 0 {
			if strings.TrimSpace(line) == queue[0].delim {
				queue = queue[1:]
				continue
			}
			if !queue[0].quoted && (strings.Contains(line, "$(") || strings.Contains(line, "`")) {
				runsCommands = true
			}
			continue
		}
		keep = append(keep, line)
		for _, m := range heredocRe.FindAllStringSubmatchIndex(line, -1) {
			if m[0] > 0 && line[m[0]-1] == '<' {
				continue // a here-string, <<<
			}
			var p pending
			switch {
			case m[4] >= 0:
				p = pending{delim: line[m[4]:m[5]], quoted: true}
			case m[6] >= 0:
				p = pending{delim: line[m[6]:m[7]], quoted: true}
			default:
				p = pending{delim: line[m[10]:m[11]], quoted: m[9] > m[8]}
			}
			queue = append(queue, p)
		}
	}
	if len(queue) > 0 {
		return script, false, false
	}
	return strings.Join(keep, "\n"), true, runsCommands
}

// expandHome turns ~, ~/x, $HOME/x and ${HOME}/x into a path under the home
// folder. ok is false when arg doesn't start with one of them.
func expandHome(arg string) (string, bool) {
	lower := strings.ToLower(arg)
	rest := ""
	switch {
	case arg == "~":
	case strings.HasPrefix(arg, "~/") || strings.HasPrefix(arg, `~\`):
		rest = arg[2:]
	case lower == "$home" || strings.HasPrefix(lower, "$home/") || strings.HasPrefix(lower, `$home\`):
		rest = strings.TrimLeft(arg[5:], `/\`)
	case lower == "${home}" || strings.HasPrefix(lower, "${home}/") || strings.HasPrefix(lower, `${home}\`):
		rest = strings.TrimLeft(arg[7:], `/\`)
	default:
		return "", false
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", true
	}
	return filepath.Join(home, rest), true
}
