package tools

import (
	"path"
	"regexp"
	"strconv"
	"strings"

	"spinui/internal/memory"
)

// SpinUI remembers the commands that work in a project, one per role: how to
// run the tests, build, lint, format, type-check, install dependencies and
// start the app. A run like
//
//	go test ./... 2>&1 | grep -v "^ok" | head -20; echo "exit=$?"
//
// is remembered as "Run the tests: `go test ./...`", and running it again
// counts a use instead of adding another entry.

// Roles a project command can have, in the order they are listed.
var commandRoles = []string{"install", "build", "test", "lint", "typecheck", "format", "run"}

// commandRoleLabels describe each role as an instruction.
var commandRoleLabels = map[string]string{
	"install":   "Install dependencies",
	"build":     "Build",
	"test":      "Run the tests",
	"lint":      "Lint",
	"typecheck": "Type-check",
	"format":    "Format the code",
	"run":       "Start the app",
}

// CommandRoleOrder is the position of a role in listings; unknown roles last.
func CommandRoleOrder(role string) int {
	for i, r := range commandRoles {
		if r == role {
			return i
		}
	}
	return len(commandRoles)
}

// projectCommand is one remembered-worthy command found in a command line.
type projectCommand struct {
	Role    string
	Command string // cleaned: no pipes into filters, redirections or echo tails
	Dir     string // folder it ran in, from a leading cd ("" for where it started)
	Focused bool   // a narrow run (one test, one file) that shouldn't replace the main command
}

// projectCommands finds the project commands in a command line that worked.
func projectCommands(command string) []projectCommand {
	command = strings.TrimSpace(command)
	if command == "" || strings.Contains(command, "<<") || strings.Contains(command, "`") {
		return nil
	}
	var out []projectCommand
	seen := map[string]bool{}
	dir := ""
	for _, segment := range splitCommandChain(command) {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		// Only what produces the output matters; later pipe stages filter it.
		stage := strings.TrimSpace(splitOutsideQuotes(segment, "|")[0])
		stage = strings.TrimSpace(stripRedirections(stage))
		stage = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(stage, "</dev/null"), "< /dev/null"))
		words := splitShellFields(stage)
		if len(words) == 0 || strings.Contains(stage, "$(") {
			continue
		}
		if programName(unquoteWord(words[0])) == "cd" {
			if len(words) == 2 {
				if next, ok := cleanSubdir(path.Join(dir, unquoteWord(words[1]))); ok {
					dir = next
				}
			}
			continue
		}

		// NAME=value prefixes stay (they are often needed), but a command
		// that sets a secret to a value is never written to memory.
		program := 0
		for program < len(words) && assignmentRe.MatchString(unquoteWord(words[program])) {
			name, value, _ := strings.Cut(unquoteWord(words[program]), "=")
			// "X_" also catches bare names: API_KEY, TOKEN, SECRET.
			if (IsSecretEnvName(name) || IsSecretEnvName("X_"+name)) && strings.TrimSpace(value) != "" {
				return nil
			}
			program++
		}
		if program == len(words) {
			continue
		}
		role, focused := classifyCommand(words[program:])
		if role == "" || seen[role] {
			continue
		}
		seen[role] = true
		out = append(out, projectCommand{Role: role, Command: strings.Join(words, " "), Dir: dir, Focused: focused})
	}
	return out
}

// cleanSubdir keeps a relative folder that stays inside where it started.
func cleanSubdir(p string) (string, bool) {
	p = path.Clean(strings.TrimSpace(p))
	if p == "." {
		return "", true
	}
	if path.IsAbs(p) || p == ".." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "~") || strings.Contains(p, "$") {
		return "", false
	}
	return p, true
}

// classifyCommand says which role a command (program and arguments, no
// NAME=value prefix) plays, and whether it is a narrow run.
func classifyCommand(words []string) (role string, focused bool) {
	if len(words) == 0 {
		return "", false
	}
	args := make([]string, len(words))
	for i, w := range words {
		args[i] = unquoteWord(w)
	}
	name := programName(args[0])
	rest := args[1:]
	sub := firstOperand(rest)

	switch name {
	// Wrappers: look at the command they run.
	case "time", "nohup":
		return classifyAfter(words, 1)
	case "timeout":
		if len(words) > 2 {
			return classifyAfter(words, 2)
		}
		return "", false
	case "npx", "bunx", "uvx":
		return classifyAfter(words, 1+countLeadingFlags(rest))
	case "uv", "poetry", "pipenv", "hatch", "pdm":
		switch sub {
		case "run":
			return classifyAfter(words, indexAfter(rest, "run")+2)
		case "sync", "install":
			if name == "uv" && sub == "install" {
				return "", false
			}
			if noPackages(rest, sub) {
				return "install", false
			}
		}
		return "", false
	case "bundle":
		switch sub {
		case "exec":
			return classifyAfter(words, indexAfter(rest, "exec")+2)
		case "install":
			return "install", false
		}
		return "", false
	case "python", "python3", "py":
		if len(rest) >= 2 && rest[0] == "-m" {
			return classifyAfter(words, 2)
		}
		if len(rest) >= 2 && strings.HasSuffix(rest[0], "manage.py") {
			switch rest[1] {
			case "test":
				return "test", isFocused(rest[2:])
			case "runserver":
				return "run", false
			}
		}
		return "", false

	case "go":
		switch sub {
		case "test":
			return "test", goTestFocused(rest)
		case "build":
			return "build", false
		case "vet":
			return "lint", false
		case "fmt":
			return "format", false
		case "run":
			return "run", false
		case "mod":
			if len(rest) > 1 && (rest[1] == "download" || rest[1] == "tidy") {
				return "install", false
			}
		}
		return "", false
	case "gofmt", "goimports":
		return "format", false
	case "golangci-lint", "staticcheck", "flake8", "pylint", "rubocop", "eslint", "biome":
		return "lint", isFocused(rest)
	case "ruff":
		if sub == "format" {
			return "format", false
		}
		return "lint", false
	case "black", "isort", "prettier", "rustfmt":
		return "format", false
	case "mypy", "pyright":
		return "typecheck", false
	case "tsc":
		for _, a := range rest {
			if a == "--noEmit" || a == "--noemit" {
				return "typecheck", false
			}
		}
		return "build", false
	case "pytest", "vitest", "jest", "mocha", "rspec", "phpunit":
		return "test", isFocused(rest)
	case "playwright":
		if sub == "test" {
			return "test", isFocused(rest[1:])
		}
		return "", false
	case "uvicorn", "gunicorn", "flask", "nodemon":
		if name == "flask" && sub != "run" {
			return "", false
		}
		return "run", false

	case "npm", "pnpm", "yarn", "bun":
		return classifyPackageScript(name, rest)
	case "pip", "pip3":
		if sub == "install" && pipInstallsProject(rest) {
			return "install", false
		}
		return "", false
	case "composer":
		if sub == "install" {
			return "install", false
		}
		return "", false
	case "cargo":
		switch sub {
		case "test":
			return "test", isFocused(rest[1:])
		case "build":
			return "build", false
		case "clippy":
			return "lint", false
		case "fmt":
			return "format", false
		case "check":
			return "typecheck", false
		case "run":
			return "run", false
		}
		return "", false
	case "make", "just":
		switch sub {
		case "":
			if name == "make" {
				return "build", false
			}
		case "test", "check", "tests":
			return "test", false
		case "build", "all":
			return "build", false
		case "lint", "vet":
			return "lint", false
		case "fmt", "format":
			return "format", false
		case "run", "dev", "serve", "start":
			return "run", false
		}
		return "", false
	case "mvn", "mvnw", "gradle", "gradlew":
		for _, a := range rest {
			switch a {
			case "test", "check":
				return "test", false
			case "package", "build", "compile", "assemble", "install":
				return "build", false
			case "bootRun", "spring-boot:run", "run":
				return "run", false
			}
		}
		return "", false
	case "dotnet", "swift", "flutter", "dart", "deno":
		switch sub {
		case "test":
			return "test", isFocused(rest[1:])
		case "build":
			return "build", false
		case "run":
			return "run", false
		case "lint", "analyze":
			return "lint", false
		case "fmt", "format":
			return "format", false
		case "restore", "pub":
			return "install", false
		}
		return "", false
	case "rake":
		if sub == "test" || sub == "spec" {
			return "test", false
		}
		return "", false
	}
	return "", false
}

// classifyAfter classifies the command that starts at words[i].
func classifyAfter(words []string, i int) (string, bool) {
	if i <= 0 || i >= len(words) {
		return "", false
	}
	return classifyCommand(words[i:])
}

// classifyPackageScript handles npm, pnpm, yarn and bun.
func classifyPackageScript(manager string, rest []string) (string, bool) {
	sub := firstOperand(rest)
	script := sub
	switch sub {
	case "install", "i", "ci", "add":
		if sub != "add" && noPackages(rest, sub) {
			return "install", false
		}
		return "", false
	case "":
		if manager == "yarn" {
			return "install", false // bare `yarn` installs
		}
		return "", false
	case "run", "run-script":
		script = firstOperand(rest[indexAfter(rest, sub)+1:])
	case "exec", "dlx", "x":
		return classifyCommand(rest[indexAfter(rest, sub)+1:])
	case "test", "build", "lint", "dev", "start":
		// `yarn test`, `pnpm build`, `bun dev`: a script run without "run".
	case "t":
		script = "test"
	}
	switch script {
	case "test", "tests", "test:unit", "unit":
		return "test", isFocused(rest)
	case "build", "compile":
		return "build", false
	case "lint", "lint:fix":
		return "lint", false
	case "typecheck", "type-check", "types", "tsc", "check-types":
		return "typecheck", false
	case "format", "fmt", "prettier":
		return "format", false
	case "dev", "start", "serve", "preview":
		return "run", false
	}
	return "", false
}

// firstOperand is the first argument that isn't a flag.
func firstOperand(args []string) string {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			return a
		}
	}
	return ""
}

// indexAfter is the position of word in args, or -1.
func indexAfter(args []string, word string) int {
	for i, a := range args {
		if a == word {
			return i
		}
	}
	return -1
}

func countLeadingFlags(args []string) int {
	n := 0
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			break
		}
		n++
	}
	return n
}

// noPackages reports whether an install command names no packages after
// its subcommand, so it installs the project's dependencies rather than
// adding one.
func noPackages(args []string, sub string) bool {
	i := indexAfter(args, sub)
	for _, a := range args[i+1:] {
		if !strings.HasPrefix(a, "-") {
			return false
		}
	}
	return true
}

// pipInstallsProject: pip install -r requirements.txt, -e ., or . install the
// project; pip install requests adds one package.
func pipInstallsProject(args []string) bool {
	for i, a := range args {
		if a == "-r" || a == "--requirement" || strings.HasPrefix(a, "-r") && len(a) > 2 {
			return true
		}
		if (a == "-e" || a == "--editable") && i+1 < len(args) && (args[i+1] == "." || strings.HasPrefix(args[i+1], "./")) {
			return true
		}
		if a == "." {
			return true
		}
	}
	return false
}

// focusFlags pick out a subset of tests.
var focusFlags = map[string]bool{"-run": true, "-k": true, "-t": true, "--testNamePattern": true, "--grep": true, "-g": true, "--test": true, "-m": true}

var testFileRe = regexp.MustCompile(`(_test\.go|\.(test|spec)\.[jt]sx?|(^|/)test_\w+\.py|_spec\.rb|\.(py|rb|ts|js|go|rs))(::.*)?$`)

// isFocused reports whether test arguments narrow the run to some tests.
func isFocused(args []string) bool {
	for _, a := range args {
		name, _, _ := strings.Cut(a, "=")
		if focusFlags[name] || strings.Contains(a, "::") || testFileRe.MatchString(a) {
			return true
		}
	}
	return false
}

// goTestFocused: `go test ./...` and `go test ./internal/...` are the whole
// suite; one package, or -run, is a narrow run.
func goTestFocused(args []string) bool {
	if isFocused(args) {
		return true
	}
	for _, a := range args[1:] { // args[0] is "test"
		if strings.HasPrefix(a, "-") || a != "" && a[0] >= '0' && a[0] <= '9' {
			continue // a flag, or a flag's value such as -timeout 30s
		}
		if !strings.HasSuffix(a, "...") {
			return true
		}
	}
	return false
}

// commandLesson is how a project command is saved.
func commandLesson(project string, pc projectCommand, cwd string) memory.Lesson {
	dir := pc.Dir
	if cwd != "" {
		dir = path.Join(cwd, pc.Dir)
	}
	key := "command:" + pc.Role
	text := commandRoleLabels[pc.Role] + ": `" + pc.Command + "`"
	if dir != "" && dir != "." {
		key += "@" + dir
		text += " (in " + dir + ")"
	} else {
		dir = ""
	}
	return memory.Lesson{
		Kind:    memory.KindCommand,
		Key:     key,
		Text:    text,
		Command: pc.Command,
		Cwd:     dir,
		Tags:    []string{pc.Role},
		Project: project,
		Source:  memory.SourceAuto,
	}
}

// projectAndDir splits run_command's cwd (relative to the workspace) into
// the project it belongs to and the folder inside it.
func (r *Registry) projectAndDir(cwd string) (project, dir string) {
	cwd = strings.Trim(path.Clean("/"+strings.ReplaceAll(strings.TrimSpace(cwd), `\`, "/")), "/")
	if cwd == "" || cwd == "." {
		return r.ActiveProjectName(), ""
	}
	first, rest, _ := strings.Cut(cwd, "/")
	if r.workspace != nil && r.workspace.ProjectExists(first) {
		return first, rest
	}
	return r.ActiveProjectName(), ""
}

// captureCommands remembers the project commands in a command line that just
// worked. Errors are ignored: memory never breaks the command's result.
func (r *Registry) captureCommands(command, cwd string) {
	found := projectCommands(command)
	if len(found) == 0 {
		return
	}
	project, dir := r.projectAndDir(cwd)
	if project == "" {
		return
	}
	store, err := r.MemoryStoreFor(project)
	if err != nil {
		return
	}
	for _, pc := range found {
		_, _ = store.RecordCommand(commandLesson(project, pc, dir), !pc.Focused)
	}
}

// legacyCommandRe matches what older SpinUI versions saved after every
// build-like command: `command "go vet ./... 2>&1 | tail" (cwd: app) succeeded`.
var legacyCommandRe = regexp.MustCompile(`^command ("(?:[^"\\]|\\.)*") \(cwd: ([^)]*)\) succeeded$`)

// convertLegacyLessons rewrites lessons saved by older versions: each raw
// command line becomes a clean command per role (or goes, when it was
// inspection or a one-off install), and failed edit anchors go. Notes written
// by the agent or the user are kept as they are.
func convertLegacyLessons(project string, lessons []memory.Lesson) []memory.Lesson {
	var kept, commands []memory.Lesson
	byKey := map[string]int{}
	for _, l := range lessons {
		switch {
		case l.Kind == "build-command" && l.Source == "" && legacyCommandRe.MatchString(l.Text):
			m := legacyCommandRe.FindStringSubmatch(l.Text)
			command, err := strconv.Unquote(m[1])
			if err != nil {
				continue
			}
			where := strings.TrimSpace(m[2])
			dir := ""
			if where != project && strings.HasPrefix(where, project+"/") {
				dir = strings.TrimPrefix(where, project+"/")
			}
			for _, pc := range projectCommands(command) {
				c := commandLesson(firstNonEmptyString(l.Project, project), pc, dir)
				c.Created, c.LastUsed = l.Created, l.Created
				if i, ok := byKey[c.Key]; ok {
					commands[i].Uses++
					if !pc.Focused || commands[i].Command == "" {
						commands[i].Command, commands[i].Text = c.Command, c.Text
					}
					if c.Created > commands[i].LastUsed {
						commands[i].LastUsed = c.Created
					}
					continue
				}
				c.Uses = 1
				byKey[c.Key] = len(commands)
				commands = append(commands, c)
			}
		case l.Kind == "edit-anchor" && l.Source == "" && strings.HasPrefix(l.Text, "edit_file on "):
			// A failed edit is stale as soon as the file changes.
		default:
			kept = append(kept, l)
		}
	}
	return append(kept, commands...)
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
