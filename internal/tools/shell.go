package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// maxCommandOutput caps the bytes returned to the agent/UI. Kept modest so a
// large directory listing or verbose build log can't be dumped into the chat
// DOM in one synchronous render (which froze the page — "Page Unresponsive").
const maxCommandOutput = 24 << 10 // 24 KiB

// maxCommandLines caps the number of lines returned, since thousands of short
// lines are as expensive to render as one huge line.
const maxCommandLines = 400

// commandTimeout bounds how long a single command may run so a hung process
// can't block the request (and the streaming response) indefinitely.
const commandTimeout = 5 * time.Minute

var (
	allowedPrograms = map[string]bool{
		// Runtimes & package managers
		"go": true, "npm": true, "npx": true, "node": true, "yarn": true, "pnpm": true, "bun": true,
		"python": true, "python3": true, "pip": true, "pip3": true, "py": true,
		"pytest": true, "tox": true, "poetry": true, "uv": true,
		"deno": true, "cargo": true, "rustc": true, "dotnet": true,
		"java": true, "javac": true, "jar": true, "gradle": true, "gradlew": true, "mvn": true, "mvnw": true,
		"ruby": true, "gem": true, "php": true, "composer": true,
		"make": true, "cmake": true, "gcc": true, "g++": true, "clang": true, "clang++": true,
		// Inspect & utilities
		"echo": true, "pwd": true, "cd": true,
		"dir": true, "ls": true, "type": true, "cat": true, "more": true, "head": true, "tail": true,
		"findstr": true, "grep": true, "rg": true, "where": true, "which": true, "wc": true, "sort": true, "uniq": true, "find": true,
		"tree":  true,
		"mkdir": true, "md": true,
		"rm": true, "rmdir": true, "del": true, "erase": true,
		"git": true, "touch": true,
		"cp": true, "copy": true, "xcopy": true, "robocopy": true, "rsync": true,
		"mv": true, "move": true, "rename": true,
		"tar": true, "zip": true, "unzip": true, "jq": true, "awk": true, "sed": true, "stat": true, "file": true, "xargs": true,
		"powershell": true, "pwsh": true, "curl": true, "wget": true,
	}

	copyLikePrograms = map[string]bool{
		"cp": true, "copy": true, "xcopy": true, "robocopy": true, "rsync": true,
		"mv": true, "move": true, "rename": true,
	}

	allowedPipePrograms = map[string]bool{
		"head": true, "tail": true, "grep": true, "rg": true, "findstr": true, "sort": true, "uniq": true,
		"wc": true, "more": true, "cat": true, "type": true,
		"jq": true, "awk": true, "sed": true, "xargs": true,
	}

	blockedPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\bformat\b`),
		regexp.MustCompile(`(?i)\bsudo\b`),
		regexp.MustCompile("(?i)\\b(shutdown|reboot)\\b"),
		regexp.MustCompile("`"),
		regexp.MustCompile(`\$\(`),
		regexp.MustCompile(`(?i)>\s*\.\.`),
		regexp.MustCompile(`(?i)>>\s*\.\.`),
		// rm/rmdir/del with any flags aimed at ., .., *, / or ~ — the whole
		// project, its parent, or the machine. (\b cannot follow "." or "*",
		// so the old pattern never matched.) Targeted deletes stay allowed.
		regexp.MustCompile(`(?i)(?:^|[\s;&|(])(?:rm|rmdir|del|erase|rd)\s+(?:[-/][a-z-]+\s+)*['"]?(?:\.{1,2}[/\\]?|\*|/|~[/\\]?|\$home[/\\]?|\$\{home\}[/\\]?)['"]?(?:\s|;|&|\||$)`),
	}

	// readOnlyArgPrograms only read what they are given, so an argument that
	// looks like a path outside the workspace is tolerated (the first operand
	// is a search pattern or an expression, not a file).
	patternFirstPrograms = map[string]bool{
		"grep": true, "rg": true, "findstr": true, "sed": true, "awk": true, "jq": true,
	}

	// inlineCodeFlags lets a runtime execute code given on the command line,
	// which nothing here can inspect.
	inlineCodeFlags = map[string][]string{
		"node":    {"-e", "--eval", "-p", "--print"},
		"deno":    {"eval"},
		"bun":     {"-e", "--eval", "-p", "--print"},
		"python":  {"-c"},
		"python3": {"-c"},
		"py":      {"-c"},
		"ruby":    {"-e"},
		"php":     {"-r"},
	}

	shellInterpreters = map[string]bool{
		"sh": true, "bash": true, "zsh": true, "dash": true, "fish": true, "ksh": true,
		"cmd": true, "powershell": true, "pwsh": true,
	}

	// gitConfigExecKeys are git settings whose value is a command git will run
	// later — from SpinUI's own git calls, outside any approval.
	gitConfigExecKey = regexp.MustCompile(`(?i)(fsmonitor|hookspath|sshcommand|askpass|editor|pager|helper|alias\.|external|textconv|filter\.|gpg\.program|core\.gitproxy|uploadpack|receivepack)`)
)

// validateShellCommand checks that a command stays inside the workspace sandbox.
func validateShellCommand(ws *Workspace, command, cwdRel string) (string, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", fmt.Errorf("command is required")
	}

	for _, re := range blockedPatterns {
		if re.MatchString(command) {
			return "", fmt.Errorf("command not allowed for safety")
		}
	}

	cwdAbs, err := resolveCommandCwd(ws, cwdRel)
	if err != nil {
		return "", err
	}

	for _, segment := range splitCommandChain(command) {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		pipes := splitOutsideQuotes(segment, "|")
		for i, stage := range pipes {
			stage = strings.TrimSpace(stage)
			if stage == "" {
				continue
			}
			if err := validateCommandStage(ws, stage, &cwdAbs, i > 0); err != nil {
				return "", err
			}
		}
	}

	return cwdAbs, nil
}

func resolveCommandCwd(ws *Workspace, cwdRel string) (string, error) {
	cwdRel = strings.TrimSpace(filepath.ToSlash(cwdRel))
	if cwdRel == "" || cwdRel == "." {
		return ws.Resolve(".")
	}
	return ws.Resolve(cwdRel)
}

func validateCommandStage(ws *Workspace, stage string, cwdAbs *string, isPipeStage bool) error {
	if err := validateRedirections(ws, stage, *cwdAbs); err != nil {
		return err
	}

	stage = stripRedirections(stage)
	name, fields, err := commandProgram(stage)
	if err != nil {
		return err
	}
	if name == "" {
		return fmt.Errorf("command not allowed for safety")
	}
	if err := validateProgramUse(name, fields); err != nil {
		return err
	}
	if err := validateStageArguments(ws, name, fields, *cwdAbs); err != nil {
		return err
	}

	if name == "cd" {
		next, err := validateCdTarget(ws, fields, *cwdAbs)
		if err != nil {
			return err
		}
		*cwdAbs = next
		return nil
	}

	if name == "mkdir" || name == "md" {
		return validateMkdirTargets(ws, fields, *cwdAbs)
	}

	if copyLikePrograms[name] {
		return validateCopyLikeTargets(ws, fields, *cwdAbs)
	}

	if isPipeStage {
		if !allowedPipePrograms[name] && !allowedPrograms[name] {
			return fmt.Errorf("command not allowed for safety: %s", name)
		}
		return nil
	}

	if allowedPrograms[name] {
		return nil
	}

	// Allow workspace-local binaries, e.g. ./node_modules/.bin/vite or my-app/bin/tool
	if strings.HasPrefix(fields[0], "./") || strings.HasPrefix(fields[0], ".\\") {
		abs, err := resolvePathWithinCwd(ws, fields[0], *cwdAbs)
		if err != nil {
			return err
		}
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			return nil
		}
	}

	return fmt.Errorf("command not allowed for safety: %s", name)
}

func validateCopyLikeTargets(ws *Workspace, fields []string, cwdAbs string) error {
	for i := 1; i < len(fields); i++ {
		target := strings.Trim(fields[i], `"'`)
		if target == "" || isCommandFlag(target) {
			continue
		}
		// Wildcards (e.g. img\*) — validate the directory portion only.
		target = strings.TrimRight(target, "*")
		target = strings.TrimRight(target, `/\`)
		if target == "" {
			continue
		}
		if _, err := resolvePathWithinCwd(ws, target, cwdAbs); err != nil {
			return err
		}
	}
	return nil
}

func isCommandFlag(arg string) bool {
	if arg == "" {
		return true
	}
	if strings.HasPrefix(arg, "/") {
		return true
	}
	if strings.HasPrefix(arg, "-") {
		return true
	}
	return false
}

func validateMkdirTargets(ws *Workspace, fields []string, cwdAbs string) error {
	for i := 1; i < len(fields); i++ {
		target := strings.Trim(fields[i], `"'`)
		if target == "" || isMkdirFlag(target) {
			continue
		}
		if _, err := resolvePathWithinCwd(ws, target, cwdAbs); err != nil {
			return err
		}
	}
	return nil
}

func isMkdirFlag(arg string) bool {
	switch {
	case strings.EqualFold(arg, "/d"), arg == "-p", strings.HasPrefix(arg, "-m"):
		return true
	case strings.HasPrefix(arg, "-") && len(arg) == 2:
		return true
	default:
		return false
	}
}

func validateCdTarget(ws *Workspace, fields []string, cwdAbs string) (string, error) {
	if len(fields) < 2 {
		return "", fmt.Errorf("cd requires a path")
	}
	idx := 1
	if strings.EqualFold(fields[0], "cd") && len(fields) > 2 && strings.EqualFold(fields[1], "/d") {
		idx = 2
	}
	target := strings.Trim(fields[idx], `"'`)
	if target == "" {
		return "", fmt.Errorf("cd requires a path")
	}
	return resolvePathWithinCwd(ws, target, cwdAbs)
}

func resolvePathWithinCwd(ws *Workspace, target, cwdAbs string) (string, error) {
	target = strings.TrimSpace(filepath.FromSlash(target))
	if target == "" {
		return "", fmt.Errorf("invalid path")
	}
	if filepath.IsAbs(target) {
		return "", fmt.Errorf("absolute paths are not allowed")
	}

	abs := filepath.Clean(filepath.Join(cwdAbs, target))
	abs, err := filepath.Abs(abs)
	if err != nil {
		return "", err
	}
	if !ws.pathWithinAllowedRoots(abs) {
		return "", fmt.Errorf("path must stay inside the workspace")
	}
	return abs, nil
}

func validateRedirections(ws *Workspace, stage, cwdAbs string) error {
	for _, target := range redirectionTargets(stage) {
		target = strings.TrimSpace(target)
		if target == "" || target == "&1" || strings.EqualFold(target, "nul") || target == "/dev/null" {
			continue
		}
		if strings.Contains(target, "..") || isGitInternal(target) {
			return fmt.Errorf("command not allowed for safety")
		}
		if _, err := resolvePathWithinCwd(ws, target, cwdAbs); err != nil {
			return fmt.Errorf("command not allowed for safety")
		}
	}
	return nil
}

func redirectionTargets(stage string) []string {
	var targets []string
	re := regexp.MustCompile(`(?i)(?:>>?|\d+>>?)\s*([^\s|&;]+)`)
	for _, match := range re.FindAllStringSubmatch(stage, -1) {
		if len(match) > 1 {
			targets = append(targets, strings.Trim(match[1], `"'`))
		}
	}
	return targets
}

func stripRedirections(stage string) string {
	re := regexp.MustCompile(`(?i)\s*(?:>>?|\d+>>?)\s*(?:[^\s|&;]+|&\d+)`)
	return strings.TrimSpace(re.ReplaceAllString(stage, ""))
}

func commandProgram(stage string) (string, []string, error) {
	stage = strings.TrimSpace(stage)
	for {
		eq := strings.Index(stage, "=")
		if eq <= 0 {
			break
		}
		space := strings.Index(stage, " ")
		if space == -1 || eq < space {
			rest := strings.TrimSpace(stage[eq+1:])
			if idx := strings.Index(rest, " "); idx != -1 {
				stage = strings.TrimSpace(rest[idx+1:])
				continue
			}
			return "", nil, fmt.Errorf("command not allowed for safety")
		}
		break
	}

	fields := splitShellFields(stage)
	if len(fields) == 0 {
		return "", nil, fmt.Errorf("command not allowed for safety")
	}

	raw := strings.Trim(fields[0], `"'`)
	name := strings.ToLower(filepath.Base(raw))
	name = strings.TrimSuffix(name, ".exe")
	name = strings.TrimSuffix(name, ".cmd")
	name = strings.TrimSuffix(name, ".bat")
	return name, fields, nil
}

// splitCommandChain splits a command line into the commands a shell would run
// one after another: on &&, ||, ;, newlines, and a lone & (run in background).
// A & that belongs to a redirection (2>&1, >&2, &>file) is not a separator.
// Quotes are respected; pipes are left for the caller.
func splitCommandChain(command string) []string {
	var parts []string
	var b strings.Builder
	inSingle, inDouble := false, false
	flush := func() {
		parts = append(parts, b.String())
		b.Reset()
	}
	for i := 0; i < len(command); i++ {
		c := command[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			b.WriteByte(c)
			continue
		}
		if inDouble {
			if c == '"' && (i == 0 || command[i-1] != '\\') {
				inDouble = false
			}
			b.WriteByte(c)
			continue
		}
		switch c {
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case '\n', '\r', ';':
			flush()
			continue
		case '&':
			if i+1 < len(command) && command[i+1] == '&' {
				flush()
				i++
				continue
			}
			prev := byte(0)
			if i > 0 {
				prev = command[i-1]
			}
			next := byte(0)
			if i+1 < len(command) {
				next = command[i+1]
			}
			if prev == '>' || prev == '<' || next == '>' {
				break // redirection, e.g. 2>&1 or &>out.log
			}
			flush()
			continue
		case '|':
			if i+1 < len(command) && command[i+1] == '|' {
				flush()
				i++
				continue
			}
		}
		b.WriteByte(c)
	}
	flush()
	return parts
}

// validateProgramUse blocks the ways an allowed program can run code the
// validator never sees: inline code (node -e, python -c), handing a command
// string to a shell (xargs sh, find -exec bash), and git settings that make
// git run a command later.
func validateProgramUse(name string, fields []string) error {
	args := make([]string, 0, len(fields))
	for _, f := range fields[1:] {
		args = append(args, strings.Trim(f, `"'`))
	}

	for _, flag := range inlineCodeFlags[name] {
		for _, a := range args {
			if a == flag || strings.HasPrefix(a, flag+"=") {
				return fmt.Errorf("command not allowed for safety: %s %s runs inline code; write a script file and run that instead", name, flag)
			}
		}
	}

	switch name {
	case "powershell", "pwsh":
		for _, a := range args {
			if strings.EqualFold(a, "-file") || strings.EqualFold(a, "-f") {
				return nil
			}
		}
		return fmt.Errorf("command not allowed for safety: %s may only run a script file (-File script.ps1)", name)
	case "xargs":
		for _, a := range args {
			if shellInterpreters[strings.ToLower(filepath.Base(a))] {
				return fmt.Errorf("command not allowed for safety: xargs may not start a shell")
			}
		}
	case "find":
		for i, a := range args {
			if (a == "-exec" || a == "-execdir" || a == "-ok" || a == "-okdir") && i+1 < len(args) {
				prog := strings.ToLower(filepath.Base(args[i+1]))
				if shellInterpreters[prog] || !allowedPrograms[prog] || prog == "rm" {
					return fmt.Errorf("command not allowed for safety: find %s %s", a, args[i+1])
				}
			}
		}
	case "git":
		for i, a := range args {
			if a == "-c" || strings.HasPrefix(a, "--config-env") {
				return fmt.Errorf("command not allowed for safety: git -c / --config-env")
			}
			if a == "config" {
				rest := strings.Join(args[i+1:], " ")
				if strings.Contains(rest, "--global") || strings.Contains(rest, "--system") {
					return fmt.Errorf("command not allowed for safety: git config outside this repository")
				}
				if gitConfigExecKey.MatchString(rest) {
					return fmt.Errorf("command not allowed for safety: that git setting runs a command")
				}
			}
		}
	}
	return nil
}

// validateStageArguments checks every argument that looks like a path — not
// just those of mkdir/cp/mv — so `cat /etc/passwd`, `ls ~` or
// `tar -czf x.tgz ../../secrets` are refused like `cd /` already was.
func validateStageArguments(ws *Workspace, name string, fields []string, cwdAbs string) error {
	if name == "echo" || name == "cd" {
		return nil // echo reads nothing; cd has its own check
	}
	skipFirstOperand := patternFirstPrograms[name]
	for i := 1; i < len(fields); i++ {
		arg := strings.Trim(fields[i], `"'`)
		if arg == "" {
			continue
		}
		if skipFirstOperand && !strings.HasPrefix(arg, "-") {
			skipFirstOperand = false
			continue
		}
		if skipFirstOperand && (arg == "-e" || arg == "--regexp" || arg == "-f") {
			i++ // the flag's value is the pattern
			skipFirstOperand = false
			continue
		}
		// --out=/abs/path, -I/usr/include
		value := arg
		if eq := strings.Index(arg, "="); eq > 0 && strings.HasPrefix(arg, "-") {
			value = arg[eq+1:]
		}
		if err := checkPathLikeArg(ws, value, cwdAbs); err != nil {
			return fmt.Errorf("command not allowed for safety: %s (%v)", arg, err)
		}
		if isGitInternal(value) && !readOnlyPrograms[name] && name != "git" {
			return fmt.Errorf("command not allowed for safety: %s changes files inside .git", name)
		}
	}
	return nil
}

var readOnlyPrograms = map[string]bool{
	"cat": true, "type": true, "more": true, "head": true, "tail": true, "ls": true, "dir": true,
	"grep": true, "rg": true, "findstr": true, "wc": true, "stat": true, "file": true, "tree": true,
	"sort": true, "uniq": true, "jq": true, "which": true, "where": true,
}

// checkPathLikeArg refuses arguments that name a place outside the workspace:
// absolute paths, home-relative paths, and .. that climbs out of it.
func checkPathLikeArg(ws *Workspace, arg, cwdAbs string) error {
	if arg == "" || strings.Contains(arg, "://") {
		return nil // URLs are not paths
	}
	lower := strings.ToLower(arg)
	if arg == "~" || strings.HasPrefix(arg, "~/") || strings.HasPrefix(arg, `~\`) ||
		strings.Contains(lower, "$home") || strings.Contains(lower, "${home}") ||
		strings.Contains(lower, "%userprofile%") || strings.Contains(lower, "%homepath%") ||
		strings.Contains(lower, "%appdata%") || strings.Contains(lower, "$env:") {
		return fmt.Errorf("home directory is outside the workspace")
	}

	isAbs := false
	if runtime.GOOS == "windows" {
		isAbs = filepath.IsAbs(arg) || strings.HasPrefix(arg, `\\`)
	} else {
		isAbs = strings.HasPrefix(arg, "/") && arg != "/dev/null"
	}
	if isAbs {
		if ws.pathWithinAllowedRoots(filepath.Clean(arg)) {
			return nil
		}
		return fmt.Errorf("absolute paths outside the workspace are not allowed")
	}

	if !strings.Contains(arg, "..") {
		return nil
	}
	clean := strings.TrimRight(strings.TrimRight(arg, "*"), `/\`)
	if clean == "" {
		return nil
	}
	if _, err := resolvePathWithinCwd(ws, clean, cwdAbs); err != nil {
		return err
	}
	return nil
}

func splitOutsideQuotes(s, sep string) []string {
	var parts []string
	var b strings.Builder
	inSingle := false
	inDouble := false
	for i := 0; i < len(s); {
		if !inSingle && !inDouble && strings.HasPrefix(s[i:], sep) {
			parts = append(parts, b.String())
			b.Reset()
			i += len(sep)
			continue
		}
		switch s[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		}
		b.WriteByte(s[i])
		i++
	}
	parts = append(parts, b.String())
	return parts
}

func splitShellFields(s string) []string {
	var fields []string
	var b strings.Builder
	inSingle := false
	inDouble := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\'' && !inDouble {
			inSingle = !inSingle
			b.WriteByte(c)
			continue
		}
		if c == '"' && !inSingle {
			inDouble = !inDouble
			b.WriteByte(c)
			continue
		}
		if (c == ' ' || c == '\t') && !inSingle && !inDouble {
			if b.Len() > 0 {
				fields = append(fields, b.String())
				b.Reset()
			}
			continue
		}
		b.WriteByte(c)
	}
	if b.Len() > 0 {
		fields = append(fields, b.String())
	}
	return fields
}

// stripRedundantCd removes a leading "cd <project>" when the shell already starts in that folder.
func stripRedundantCd(command, cwdRel string) string {
	cwdRel = strings.TrimSpace(filepath.ToSlash(cwdRel))
	if cwdRel == "" || cwdRel == "." {
		return command
	}
	segments := splitOutsideQuotes(command, "&&")
	if len(segments) == 0 {
		return command
	}
	first := strings.TrimSpace(segments[0])
	fields := splitShellFields(first)
	if len(fields) < 2 || !strings.EqualFold(fields[0], "cd") {
		return command
	}
	idx := 1
	if len(fields) > 2 && strings.EqualFold(fields[1], "/d") {
		idx = 2
	}
	if idx >= len(fields) {
		return command
	}
	target := strings.Trim(filepath.ToSlash(strings.Trim(fields[idx], `"'`)), "/")
	if target != cwdRel {
		return command
	}
	rest := strings.TrimSpace(command[len(first):])
	for _, sep := range []string{"&&", "||", ";"} {
		if strings.HasPrefix(rest, sep) {
			return strings.TrimSpace(rest[len(sep):])
		}
	}
	return strings.TrimSpace(rest)
}

// colorEnv makes CLI tools emit ANSI colour even though they are not attached
// to a TTY. Tools like git, npm and go check isatty and fall back to plain
// text otherwise, which is why the terminal pane showed uncoloured output
// while the same command is colourful in PowerShell.
//
// Only the interactive terminal asks for this. Agent tool calls stay plain:
// escape sequences in a tool result are noise the model has to pay for.
func colorEnv() []string {
	return append(shellBaseEnv(),
		"TERM=xterm-256color",
		"CLICOLOR=1",
		"CLICOLOR_FORCE=1", // BSD/macOS conventions (ls, grep, …)
		"FORCE_COLOR=1",    // node, npm, jest, vite, …
		"PY_COLORS=1",
		"GIT_PAGER=cat", // never hand output to a pager we cannot drive
		// git reads this before any config file; the value is a space
		// separated list of single-quoted key=value pairs.
		"GIT_CONFIG_PARAMETERS='color.ui=always'",
	)
}

// secretEnvSuffixes mark variables that hold credentials. SpinUI loads the
// user's provider keys and GitHub token into its own environment; the commands
// and dev servers it starts run code the model wrote or a cloned repo shipped,
// so they must not inherit them ("echo $ANTHROPIC_API_KEY" would otherwise be
// one tool call away).
var secretEnvSuffixes = []string{
	"_API_KEY", "_APIKEY", "_TOKEN", "_SECRET", "_SECRET_KEY",
	"_SECRET_ACCESS_KEY", "_PASSWORD", "_PASSWD", "_CREDENTIALS", "_PRIVATE_KEY",
}

// IsSecretEnvName reports whether an environment variable name looks like it
// carries a credential.
func IsSecretEnvName(name string) bool {
	upper := strings.ToUpper(strings.TrimSpace(name))
	if upper == "" {
		return false
	}
	switch upper {
	case "GH_TOKEN", "GITHUB_TOKEN", "GITLAB_TOKEN", "NPM_TOKEN", "HF_TOKEN":
		return true
	}
	for _, suffix := range secretEnvSuffixes {
		if strings.HasSuffix(upper, suffix) {
			return true
		}
	}
	return false
}

// SanitizedEnv is os.Environ() minus anything IsSecretEnvName flags.
func SanitizedEnv() []string {
	src := os.Environ()
	out := make([]string, 0, len(src))
	for _, kv := range src {
		name := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			name = kv[:i]
		}
		if IsSecretEnvName(name) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// shellBaseEnv is the environment for every sandboxed shell command.
// On Windows it forces UTF-8 Python I/O so emoji/print banners do not crash
// with UnicodeEncodeError under the legacy cp1252 console codec.
func shellBaseEnv() []string {
	env := SanitizedEnv()
	if runtime.GOOS == "windows" {
		env = append(env,
			"PYTHONUTF8=1",
			"PYTHONIOENCODING=utf-8",
		)
	}
	return env
}

// runShellCommand runs command until it ends, ctx is done (the agent run
// was stopped), or commandTimeout passes. Stopping kills every process the
// command started.
func runShellCommand(ctx context.Context, ws *Workspace, command, cwdRel, defaultProject string, color bool) Result {
	command = strings.TrimSpace(command)
	if strings.TrimSpace(cwdRel) == "" && strings.TrimSpace(defaultProject) != "" && ws.ProjectExists(defaultProject) {
		cwdRel = defaultProject
	}
	command = stripRedundantCd(command, cwdRel)

	cwdAbs, err := validateShellCommand(ws, command, cwdRel)
	if err != nil {
		return Result{Error: err.Error()}
	}

	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	execCommand := command
	if runtime.GOOS == "windows" {
		execCommand = ensurePowerShellUTF8(rewriteWindowsUnixAliases(command))
	}

	cmd := newShellCommand(ctx, execCommand)
	cmd.Dir = cwdAbs
	if color {
		cmd.Env = colorEnv()
	} else {
		cmd.Env = shellBaseEnv()
	}

	out, runErr := cmd.CombinedOutput()
	output := truncateCommandOutput(strings.TrimSpace(string(out)))

	if ctx.Err() == context.DeadlineExceeded {
		return Result{
			Output:   output,
			Error:    fmt.Sprintf("command timed out after %s and was stopped", commandTimeout),
			ExitCode: -1,
		}
	}
	if ctx.Err() == context.Canceled {
		return Result{Output: output, Error: "stopped because the user stopped the task", ExitCode: -1}
	}
	if runErr != nil {
		exitCode := -1
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		}
		// Prefer real stderr/stdout; hide bare "exit status N" when output already explains the failure.
		errText := runErr.Error()
		if output != "" && strings.HasPrefix(errText, "exit status ") {
			return Result{Output: output, Error: "", ExitCode: exitCode}
		}
		return Result{Output: output, Error: errText, ExitCode: exitCode}
	}
	return Result{Output: output}
}

// rewriteWindowsUnixAliases maps common Unix commands onto cmd.exe builtins so
// the Studio terminal feels closer to a normal shell on Windows (e.g. ls → dir).
func rewriteWindowsUnixAliases(command string) string {
	return rewriteWindowsUnixChain(command)
}

// psUTF8Preamble makes Windows PowerShell read and write UTF-8.
//
// Windows PowerShell 5.1 decodes files without a BOM using the ANSI code page,
// so `Get-Content` on a UTF-8 source file turns every non-ASCII character into
// mojibake ("─" arrives as "â”€") before the output ever reaches us. Setting the
// default only for the reading cmdlets is deliberate: applying it to writers
// too would make 5.1 add a BOM to every file the agent creates.
//
// Only single quotes appear here, so the preamble can be injected into a
// double-quoted -Command argument without disturbing its quoting.
const psUTF8Preamble = `$PSDefaultParameterValues['Get-Content:Encoding']='utf8';` +
	`$PSDefaultParameterValues['Select-String:Encoding']='utf8';` +
	`[Console]::OutputEncoding=[System.Text.Encoding]::UTF8;`

// psInvocationRe matches a powershell/pwsh call up to the opening quote of its
// command text, including any flags in between (-NoProfile, -Command, …).
var psInvocationRe = regexp.MustCompile(`(?i)(^|[\s&|(])(powershell|pwsh)(\.exe)?((?:\s+-{1,2}[A-Za-z]+)*)\s+"`)

// ensurePowerShellUTF8 prefixes the encoding preamble to PowerShell commands
// passed as a double-quoted string. Invocations we cannot safely rewrite —
// -File scripts, -EncodedCommand payloads, single-quoted command text — are
// left untouched; the console code page still fixes their output encoding.
func ensurePowerShellUTF8(command string) string {
	if strings.Contains(command, psUTF8Preamble) {
		return command
	}
	return psInvocationRe.ReplaceAllStringFunc(command, func(match string) string {
		lower := strings.ToLower(match)
		if strings.Contains(lower, "-file") || strings.Contains(lower, "-encodedcommand") {
			return match
		}
		return match + psUTF8Preamble
	})
}

func rewriteWindowsUnixChain(command string) string {
	for _, sep := range []string{"&&", "||", ";"} {
		parts := splitOutsideQuotes(command, sep)
		if len(parts) <= 1 {
			continue
		}
		for i, part := range parts {
			parts[i] = rewriteWindowsUnixChain(strings.TrimSpace(part))
		}
		return strings.Join(parts, " "+sep+" ")
	}
	return rewriteWindowsUnixPipes(command)
}

func rewriteWindowsUnixPipes(command string) string {
	parts := splitOutsideQuotes(command, "|")
	if len(parts) <= 1 {
		return rewriteWindowsUnixStage(strings.TrimSpace(command))
	}
	for i, part := range parts {
		parts[i] = rewriteWindowsUnixStage(strings.TrimSpace(part))
	}
	return strings.Join(parts, " | ")
}

func rewriteWindowsUnixStage(stage string) string {
	name, fields, err := commandProgram(stage)
	if err != nil || name == "" || len(fields) == 0 {
		return stage
	}
	rest := ""
	if len(fields) > 1 {
		rest = strings.Join(fields[1:], " ")
	}
	switch name {
	case "ls":
		if rest == "" {
			return "dir /b"
		}
		return "dir /b " + rest
	case "cat":
		if rest == "" {
			return stage
		}
		return "type " + rest
	case "pwd":
		return "cd"
	case "clear":
		return "cls"
	case "rm":
		if rest == "" {
			return stage
		}
		return "del /q " + rest
	case "cp":
		if rest == "" {
			return stage
		}
		return "copy " + rest
	case "mv":
		if rest == "" {
			return stage
		}
		return "move " + rest
	case "touch":
		if len(fields) < 2 {
			return stage
		}
		return "type nul >> " + fields[1]
	default:
		return stage
	}
}

// truncateCommandOutput bounds output by both line count and byte size so it
// can be rendered in the chat without freezing the browser.
func truncateCommandOutput(output string) string {
	truncated := false

	if lines := strings.Split(output, "\n"); len(lines) > maxCommandLines {
		output = strings.Join(lines[:maxCommandLines], "\n")
		truncated = true
	}
	if len(output) > maxCommandOutput {
		output = output[:maxCommandOutput]
		truncated = true
	}
	if truncated {
		output += "\n… output truncated (too long to display in full)"
	}
	return output
}

// stopTreeOnCancel makes cancelling cmd's context kill every process the
// command started, not only the shell: a stopped `npm test` must not leave
// its test runner behind. WaitDelay stops Wait from blocking on output pipes
// that a stray grandchild still holds open.
func stopTreeOnCancel(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		killProcessTree(cmd)
		return nil
	}
	cmd.WaitDelay = 3 * time.Second
}
