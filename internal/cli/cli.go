// Package cli is the spinui command: the terminal UI, the browser IDE server,
// `spinui open`, one-shot runs and first-time setup.
package cli

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"golang.org/x/term"

	"spinui/internal/mcp"
	"spinui/internal/server"
	"spinui/internal/tools"
	"spinui/internal/tui"
	"spinui/internal/update"
)

// Version is set at build time: -ldflags "-X spinui/internal/cli.Version=v1.2.3".
var Version = "dev"

var (
	accent  = lipgloss.AdaptiveColor{Light: "#5B4BDB", Dark: "#A99BFF"}
	muted   = lipgloss.AdaptiveColor{Light: "#6B6F7B", Dark: "#8B8FA3"}
	okColor = lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#5FD38D"}
	warnCol = lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#F2C14E"}
	errCol  = lipgloss.AdaptiveColor{Light: "#CF222E", Dark: "#FF7B72"}

	brandStyle = lipgloss.NewStyle().Foreground(accent).Bold(true)
	mutedStyle = lipgloss.NewStyle().Foreground(muted)
	boldStyle  = lipgloss.NewStyle().Bold(true)
	okStyle    = lipgloss.NewStyle().Foreground(okColor)
	warnStyle  = lipgloss.NewStyle().Foreground(warnCol)
	errStyle   = lipgloss.NewStyle().Foreground(errCol)
	cmdStyle   = lipgloss.NewStyle().Foreground(accent)
)

// brand is SpinUI's face and a name after it, as the terminal UI's header
// shows them: "◕◕ SpinUI".
func brand(name string) string { return tui.StaticFace() + " " + brandStyle.Render(name) }

// startIntegrations connects the user's MCP servers in the background and
// offers their tools to the agent. Called only by commands that run the agent
// or the server, so `spinui help` never starts anything.
func startIntegrations() func() {
	mcp.ClientVersion = Version
	tools.SetExternalTools(mcp.Default())
	if err := mcp.Default().Sync(); err != nil {
		slog.Warn("MCP servers not loaded", "error", err)
	}
	return mcp.Default().Close
}

// Run executes the spinui command line and returns the process exit code.
func Run(args []string) int {
	configureLogging(args)
	server.Version = Version
	update.RecordStartup() // so a running copy notices when an update replaces it
	if runtime.GOOS == "windows" {
		update.CleanupOld() // binaries a Windows update moved aside
	}
	// A Windows console prints colour codes as text unless told to read them.
	if restore, err := termenv.EnableVirtualTerminalProcessing(termenv.NewOutput(os.Stdout)); err == nil {
		defer restore() //nolint:errcheck // best effort
	}
	if len(args) == 0 || !map[string]bool{
		"help": true, "-h": true, "--help": true, "version": true, "-v": true, "--version": true,
		"setup": true, "config": true, "mcp": true, "skills": true, "update": true,
	}[args[0]] {
		defer startIntegrations()()
	}

	if len(args) == 0 {
		if task := readTaskFromStdin(); task != "" {
			return runOnce(".", task, false)
		}
		if isTerminal(os.Stdin) && isTerminal(os.Stdout) {
			return cmdTUI(nil)
		}
		// Launched by a service manager or preview harness: no terminal to
		// draw a UI in, so serve the browser IDE as before.
		return cmdWeb([]string{"--no-open"})
	}

	switch args[0] {
	case "help", "-h", "--help":
		printHelp(os.Stdout)
		return 0
	case "version", "-v", "--version":
		if len(args) > 1 && args[1] == "--banner" {
			printBanner()
			return 0
		}
		fmt.Printf("spinui %s\n", Version)
		return 0
	case "web", "serve":
		return cmdWeb(args[1:])
	case "open":
		return cmdOpen(args[1:])
	case "tui", "chat":
		return cmdTUI(args[1:])
	case "--resume", "-r":
		return cmdTUI(args)
	case "run", "--cli", "-c":
		return cmdRun(args[1:])
	case "setup", "config":
		return cmdSetup(args[1:])
	case "mcp":
		return cmdMCP(args[1:])
	case "skills":
		return cmdSkills(args[1:])
	case "update", "upgrade":
		return cmdUpdate(args[1:])
	}

	if strings.HasPrefix(args[0], "-") {
		fmt.Fprintf(os.Stderr, "%s unknown flag %s\n\n", errStyle.Render("✗"), args[0])
		printHelp(os.Stderr)
		return 2
	}
	// `spinui ~/code/app` — like `code .`, a folder argument opens it.
	if len(args) == 1 {
		if info, err := os.Stat(args[0]); err == nil && info.IsDir() {
			return cmdTUI(args)
		}
	}
	// A bare word that is neither a command nor a folder is far more likely a
	// typo, or a command from a newer SpinUI, than a task. Running it would
	// start the agent and spend money, so point to `spinui run` instead.
	if !strings.ContainsAny(args[0], " \t\n") {
		fmt.Fprintf(os.Stderr, "%s unknown command %q. See %s.\n  To give the agent a task: %s\n",
			errStyle.Render("✗"), args[0], cmdStyle.Render("spinui help"), cmdStyle.Render(fmt.Sprintf("spinui run %q", strings.Join(args, " "))))
		return 2
	}
	// Back-compat: `spinui "add a health check endpoint"` runs one task.
	return cmdRun(args)
}

func printHelp(w io.Writer) {
	row := func(cmd, desc string) string {
		return fmt.Sprintf("    %s %s\n", cmdStyle.Render(fmt.Sprintf("%-22s", cmd)), desc)
	}
	var b strings.Builder
	if f, ok := w.(*os.File); ok && isTerminal(f) {
		b.WriteString("\n")
		width := 80
		if w, _, err := term.GetSize(int(f.Fd())); err == nil && w > 0 {
			width = w
		}
		for _, line := range strings.Split(tui.Wordmark(width-4), "\n") {
			b.WriteString("  " + line + "\n")
		}
		b.WriteString("\n  " + mutedStyle.Render("an agentic harness for building things") + "\n\n")
	} else {
		b.WriteString("\n  " + brand("SpinUI") + mutedStyle.Render("  an agentic harness for building things") + "\n\n")
	}
	b.WriteString("  " + boldStyle.Render("Usage") + "\n")
	b.WriteString(row("spinui", "Chat with the agent about this folder (terminal UI)"))
	b.WriteString(row("spinui --resume", "Resume the last terminal chat in this folder"))
	b.WriteString(row("spinui <folder>", "Terminal UI for another folder"))
	b.WriteString(row("spinui open [folder]", "Open a folder in the browser IDE"))
	b.WriteString(row("spinui web", "Start the browser IDE"))
	b.WriteString(row(`spinui run "<task>"`, "Run one task in this folder, then exit"))
	b.WriteString(row("spinui setup", "Add or change API keys"))
	b.WriteString(row("spinui mcp", "Add or list MCP servers (tools for the agent)"))
	b.WriteString(row("spinui skills", "Add or list skills (instructions for the agent)"))
	b.WriteString(row("spinui update", "Install the latest SpinUI release (asks first)"))
	b.WriteString(row("spinui version", "Print the version"))
	b.WriteString("\n  " + boldStyle.Render("Options") + "\n")
	b.WriteString(row("web --port N", "Listen on port N (default $PORT, else 8080 or a free one)"))
	b.WriteString(row("web --no-open", "Do not open a browser tab"))
	b.WriteString(row("run --yes", "Run shell commands without asking"))
	b.WriteString(row("run --dir <folder>", "Work in <folder> instead of this one"))
	if p, err := GlobalEnvPath(); err == nil {
		b.WriteString("\n  " + mutedStyle.Render("Settings: "+tildePath(p)) + "\n")
	}
	b.WriteString("\n")
	fmt.Fprint(w, b.String())
}

// configureLogging keeps structured logs out of the way of humans: JSON on
// stdout for services (unchanged), warnings only on a terminal, and a log
// file for the full-screen UI, which owns the terminal.
func configureLogging(args []string) {
	tui := (len(args) == 0 && isTerminal(os.Stdin) && isTerminal(os.Stdout)) ||
		(len(args) > 0 && (args[0] == "tui" || args[0] == "chat" || args[0] == "--resume" || args[0] == "-r"))
	if len(args) == 1 && !tui {
		if info, err := os.Stat(args[0]); err == nil && info.IsDir() {
			tui = true
		}
	}
	switch {
	case tui:
		w := io.Discard
		if dir, err := ConfigDir(); err == nil && os.MkdirAll(dir, 0o700) == nil {
			if f, err := os.OpenFile(filepath.Join(dir, "spinui.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
				w = f
			}
		}
		slog.SetDefault(slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo})))
	case isTerminal(os.Stdout):
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	default:
		slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	}
}

func isTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

// stdinTaskGrace is how long we wait for piped input before assuming stdin is
// an idle pipe. Launchers (dev-server harnesses, service managers, `nohup`)
// attach a pipe that never carries data and never closes; without a deadline
// the read blocks forever and the web server never starts.
const stdinTaskGrace = 300 * time.Millisecond

func readTaskFromStdin() string {
	info, err := os.Stdin.Stat()
	if err != nil || (info.Mode()&os.ModeCharDevice) != 0 {
		return ""
	}
	result := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		var lines []string
		for scanner.Scan() {
			lines = append(lines, scanner.Text())
		}
		result <- strings.TrimSpace(strings.Join(lines, "\n"))
	}()
	select {
	case task := <-result:
		return task
	case <-time.After(stdinTaskGrace):
		return ""
	}
}

// tildePath shortens a path under the home directory to ~/….
func tildePath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+string(os.PathSeparator)) {
		return "~" + p[len(home):]
	}
	return p
}

func envPort() string {
	if p := strings.TrimSpace(os.Getenv("PORT")); p != "" {
		return p
	}
	return "8080"
}
