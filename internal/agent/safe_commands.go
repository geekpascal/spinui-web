package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"spinui/internal/tools"
)

// commandNeedsApproval says whether a run_command call waits for the user.
// A blocked command never runs, so there is nothing to ask (the tool returns
// why). A command the checker can't vouch for always asks, and the approval
// handlers ask about it even with /auto or YOLO on. Everything else asks
// unless it only reads.
func commandNeedsApproval(reg *tools.Registry, argsJSON string) bool {
	switch reg.CheckRunCommand(argsJSON).Verdict {
	case tools.CommandBlocked:
		return false
	case tools.CommandAsks:
		return true
	}
	cmd, _ := extractRunCommandArgs(argsJSON)
	return !isSafeReadOnlyCommand(cmd)
}

// isSafeReadOnlyCommand reports whether command is strictly read-only and safe
// to run without interrupting the user with an approval prompt.
//
// It allows only a short list of programs, and for the ones with an option
// that writes a file or runs another program (sort, uniq, tree, file, rg, git,
// go) only the flags known to be harmless. Anything it doesn't recognise needs
// approval. The command checker in internal/tools/shell_check.go still looks
// at every path and argument before the command runs.
// Set SPINUI_PROMPT_READONLY=1 to prompt for read-only commands too.
func isSafeReadOnlyCommand(command string) bool {
	if strings.TrimSpace(os.Getenv("SPINUI_PROMPT_READONLY")) == "1" {
		return false
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return false
	}
	if !plainShellText(command, runtime.GOOS == "windows") {
		return false
	}
	if hasUnquotedRedirectionOrBackground(command) {
		return false
	}

	segments := splitSafeSegments(command)
	if len(segments) == 0 {
		return false
	}

	sawReadCmd := false
	for _, seg := range segments {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			return false
		}
		fields, ok := splitQuotedWords(seg)
		if !ok || len(fields) == 0 {
			return false
		}
		prog := normalizeProgName(fields[0])
		if prog == "" {
			return false
		}
		if prog == "cd" {
			if len(fields) != 2 {
				return false
			}
			continue
		}
		if !isSafeReadOnlySegment(prog, fields[1:]) {
			return false
		}
		sawReadCmd = true
	}
	return sawReadCmd
}

// plainShellText rejects the characters that make a shell do more than run the
// words it was given, so the simple quote tracking below reads the command the
// way the shell will.
//
// On Unix (sh -c) that is a backslash, which would make the quote tracking
// unreliable, a backtick, and $ outside single quotes (command substitution,
// and variables such as $ANTHROPIC_API_KEY). On Windows (cmd /C) it is %
// (variables), ^ (escapes) and any < or >, quoted or not, since cmd's quoting
// differs from sh's.
func plainShellText(s string, windows bool) bool {
	if strings.ContainsAny(s, "\n\r`\x00") {
		return false
	}
	if windows {
		return !strings.ContainsAny(s, "%^<>")
	}
	if strings.Contains(s, `\`) {
		return false
	}
	inSingle, inDouble := false, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case inSingle:
			if c == '\'' {
				inSingle = false
			}
		case c == '$':
			return false
		case inDouble:
			if c == '"' {
				inDouble = false
			}
		case c == '\'':
			inSingle = true
		case c == '"':
			inDouble = true
		}
	}
	return !inSingle && !inDouble
}

func normalizeProgName(raw string) string {
	if strings.Contains(raw, "=") && !strings.HasPrefix(raw, "-") {
		return "" // reject leading ENV=val assignments
	}
	if strings.ContainsAny(raw, `/\*?[(){}`) {
		return "" // only allow bare command names
	}
	name := strings.ToLower(filepath.Base(raw))
	name = strings.TrimSuffix(name, ".exe")
	return name
}

// argSpec lists the options a program may be given without approval.
type argSpec struct {
	bools    string          // short flags without a value; may be bundled (-rn)
	values   string          // short flags that take a value (-k2 or -k 2)
	longs    map[string]bool // long flags without a value
	longVals map[string]bool // long flags with a value (--key=2 or --key 2)
	operands int             // most non-flag arguments allowed; -1 for any
}

func (s argSpec) allows(args []string) bool {
	operands := 0
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			operands += len(args) - i - 1
			i = len(args)
		case strings.HasPrefix(a, "--"):
			name, _, hasValue := strings.Cut(a, "=")
			switch {
			case s.longs[name] && !hasValue:
			case s.longVals[name]:
				if !hasValue {
					i++
					if i >= len(args) {
						return false
					}
				}
			default:
				return false
			}
		case strings.HasPrefix(a, "-") && len(a) > 1:
		flags:
			for j := 1; j < len(a); j++ {
				c := a[j]
				switch {
				case strings.IndexByte(s.bools, c) >= 0:
				case strings.IndexByte(s.values, c) >= 0:
					if j == len(a)-1 {
						i++
						if i >= len(args) {
							return false
						}
					}
					break flags // the rest of this argument is the value
				default:
					return false
				}
			}
		default:
			operands++
		}
	}
	return s.operands < 0 || operands <= s.operands
}

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

var (
	// sort: -o/--output writes a file, and --compress-program runs a program
	// (with -S 1 on any input), so only ordering flags are allowed.
	sortArgs = argSpec{
		bools:  "bdfghMnrsuVz",
		values: "kt",
		longs: set("--ignore-leading-blanks", "--dictionary-order", "--ignore-case", "--general-numeric-sort",
			"--human-numeric-sort", "--month-sort", "--numeric-sort", "--reverse", "--stable", "--unique",
			"--version-sort", "--zero-terminated"),
		longVals: set("--key", "--field-separator"),
		operands: -1,
	}
	// uniq: a second operand is an output file that uniq overwrites.
	uniqArgs = argSpec{
		bools:    "cdiuz",
		values:   "fsw",
		longs:    set("--count", "--repeated", "--ignore-case", "--unique", "--zero-terminated"),
		longVals: set("--skip-fields", "--skip-chars", "--check-chars"),
		operands: 1,
	}
	// tree: -o writes its listing to a file and -R writes 00Tree.html files.
	treeArgs = argSpec{
		bools:    "aACdDfFghilnNpQrstuvx",
		values:   "ILP",
		longs:    set("--dirsfirst", "--du", "--gitignore", "--ignore-case", "--matchdirs", "--noreport", "--prune"),
		longVals: set("--charset", "--filelimit", "--sort", "--timefmt"),
		operands: -1,
	}
	// file: -C compiles a magic file into the current folder.
	fileArgs = argSpec{
		bools:  "bhiIkLNnprsvzZ0",
		values: "eFfmP",
		longs: set("--brief", "--dereference", "--keep-going", "--mime", "--mime-type", "--mime-encoding",
			"--no-dereference", "--no-pad", "--preserve-date", "--raw", "--special-files", "--uncompress"),
		longVals: set("--exclude", "--separator", "--files-from", "--magic-file"),
		operands: -1,
	}
)

func isSafeReadOnlySegment(prog string, args []string) bool {
	switch prog {
	case "ls", "dir", "pwd", "wc", "head", "tail", "cat", "stat", "which", "where", "grep", "echo":
		return true
	case "sort":
		return sortArgs.allows(args)
	case "uniq":
		return uniqArgs.allows(args)
	case "tree":
		return treeArgs.allows(args)
	case "file":
		return fileArgs.allows(args)
	case "rg":
		for _, a := range args {
			// --pre runs a program on every file; --hostname-bin runs one to
			// build hyperlinks.
			if strings.HasPrefix(a, "--pre") || strings.HasPrefix(a, "--hostname-bin") {
				return false
			}
		}
		return true
	case "git":
		return isSafeReadOnlyGit(args)
	case "go":
		if len(args) == 0 {
			return false
		}
		switch args[0] {
		case "version":
			return len(args) == 1
		case "env":
			for _, a := range args[1:] {
				// Go's flag package reads --w like -w.
				name, _, _ := strings.Cut(strings.TrimPrefix(a, "-"), "=")
				if name == "-w" || name == "-u" || name == "w" || name == "u" {
					return false
				}
			}
			return true
		}
		return false
	case "node", "npm", "pnpm", "yarn", "bun", "python", "python3", "rustc", "cargo", "java", "ruby", "php":
		return len(args) == 1 && (args[0] == "-v" || args[0] == "-V" || args[0] == "--version")
	default:
		return false
	}
}

// gitWritesFile reports whether a git argument names --output (or an
// abbreviation of it, which git's option parser may accept).
func gitWritesFile(a string) bool {
	name, _, _ := strings.Cut(a, "=")
	return a == "-o" || (len(name) >= 5 && strings.HasPrefix("--output-directory", name))
}

func isSafeReadOnlyGit(args []string) bool {
	// Walk past safe global flags like -C <dir> or --no-pager; reject anything
	// that can inject config, hooks, or external helpers.
	i := 0
	for i < len(args) && strings.HasPrefix(args[i], "-") {
		a := args[i]
		switch {
		case a == "--no-pager" || a == "-P":
			i++
		case a == "-C":
			if i+1 >= len(args) {
				return false
			}
			i += 2
		default:
			return false
		}
	}
	if i >= len(args) {
		return false
	}
	sub := args[i]
	rest := args[i+1:]

	switch sub {
	case "status", "diff", "log", "show", "rev-parse", "describe", "ls-files", "blame", "shortlog", "rev-list":
		for _, a := range rest {
			if gitWritesFile(a) || strings.HasPrefix(a, "--ext-diff") || strings.HasPrefix(a, "--textconv") || a == "--no-index" {
				return false
			}
		}
		return true
	case "branch":
		for _, a := range rest {
			switch a {
			case "-a", "--all", "-r", "--remotes", "-v", "-vv", "--verbose", "--list", "--show-current", "--no-color", "--merged", "--no-merged":
			default:
				return false // reject branch creation/deletion/rename flags & args
			}
		}
		return true
	case "tag":
		if len(rest) == 0 {
			return true
		}
		for _, a := range rest {
			if a == "-l" || a == "--list" || strings.HasPrefix(a, "--sort=") || a == "--no-color" {
				continue
			}
			return false
		}
		return true
	case "remote":
		// "git remote show" contacts the remote, so it isn't offered here.
		if len(rest) == 0 {
			return true
		}
		if len(rest) == 1 && (rest[0] == "-v" || rest[0] == "--verbose") {
			return true
		}
		return rest[0] == "get-url" && len(rest) >= 2
	default:
		return false
	}
}

func hasUnquotedRedirectionOrBackground(s string) bool {
	inSingle, inDouble := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		if inDouble {
			if c == '"' && (i == 0 || s[i-1] != '\\') {
				inDouble = false
			}
			continue
		}
		switch c {
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case '>', '<':
			return true
		case '&':
			if i+1 < len(s) && s[i+1] == '&' {
				i++ // logical AND is allowed
				continue
			}
			return true // lone & backgrounds a process
		}
	}
	return inSingle || inDouble
}

func splitSafeSegments(s string) []string {
	var parts []string
	var b strings.Builder
	inSingle, inDouble := false, false
	flush := func() {
		parts = append(parts, b.String())
		b.Reset()
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			b.WriteByte(c)
			continue
		}
		if inDouble {
			if c == '"' && (i == 0 || s[i-1] != '\\') {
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
		case ';':
			flush()
			continue
		case '|':
			flush()
			if i+1 < len(s) && s[i+1] == '|' {
				i++
			}
			continue
		case '&':
			if i+1 < len(s) && s[i+1] == '&' {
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

func splitQuotedWords(s string) ([]string, bool) {
	var words []string
	var cur strings.Builder
	inSingle, inDouble, inWord := false, false, false

	for i := 0; i < len(s); i++ {
		c := s[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		if inDouble {
			if c == '\\' && i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
				continue
			}
			if c == '"' {
				inDouble = false
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		switch c {
		case ' ', '\t':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		case '\'':
			inSingle = true
			inWord = true
		case '"':
			inDouble = true
			inWord = true
		case '\\':
			if i+1 >= len(s) {
				return nil, false
			}
			i++
			cur.WriteByte(s[i])
			inWord = true
		default:
			cur.WriteByte(c)
			inWord = true
		}
	}
	if inSingle || inDouble {
		return nil, false
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words, true
}
