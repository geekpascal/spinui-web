package main

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"spinui/internal/agent"
	"spinui/internal/llm"
	"spinui/internal/paths"
	"spinui/internal/server"
	"spinui/internal/store"
	"spinui/internal/tools"
)

func main() {
	// Configure structured logging
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	agent.MustLoadEnv()

	// Prune session workspaces nothing has touched in a while, in the
	// background. This deletes generated code, so it says what it removed
	// rather than doing it silently.
	go func() {
		days := paths.RetentionDays()
		pruned, err := paths.PruneOldSessions(days)
		if err != nil {
			slog.Error("Pruning old sessions failed", "error", err)
			return
		}
		for _, id := range pruned {
			slog.Warn("Deleted session workspace untouched beyond retention",
				"session", id, "retentionDays", days,
				"hint", "set SPINUI_RETENTION_DAYS to change or 0 to disable")
		}
	}()

	args := os.Args[1:]
	if len(args) > 0 && (args[0] == "--cli" || args[0] == "-c") {
		runCLI(strings.Join(args[1:], " "))
		return
	}

	if task := strings.TrimSpace(strings.Join(args, " ")); task != "" {
		runCLI(task)
		return
	}

	if task := readTaskFromStdin(); task != "" {
		runCLI(task)
		return
	}

	runWeb()
}

func runWeb() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Warn if no provider API key is configured.
	warnMissingKeys()

	srv := server.New(port)

	// Graceful shutdown on SIGINT / SIGTERM.
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		slog.Info("Shutting down gracefully…")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			slog.Error("Shutdown error", "error", err)
		}
		if err := store.Close(); err != nil {
			slog.Error("DB close error", "error", err)
		}
	}()

	if err := srv.ListenAndServe(); err != nil {
		slog.Error("Server error", "error", err)
		os.Exit(1)
	}
}

// warnMissingKeys prints a warning if none of the major provider keys are set.
func warnMissingKeys() {
	keyVars := []struct {
		env      string
		label    string
		fallback string
	}{
		{"DEEPSEEK_API_KEY", "DeepSeek", "https://platform.deepseek.com"},
		{"GEMINI_API_KEY", "Gemini", "https://aistudio.google.com/apikey"},
		{"OPENAI_API_KEY", "OpenAI", "https://platform.openai.com/api-keys"},
		{"ANTHROPIC_API_KEY", "Anthropic", "https://console.anthropic.com/settings/keys"},
		{"MOONSHOT_API_KEY", "Kimi", "https://platform.moonshot.ai"},
		{"GROQ_API_KEY", "Groq", "https://console.groq.com/keys"},
		{"OPENROUTER_API_KEY", "OpenRouter", "https://openrouter.ai/keys"},
	}

	var found []string
	var missing []string
	for _, kv := range keyVars {
		val := strings.TrimSpace(os.Getenv(kv.env))
		if val != "" && !strings.Contains(strings.ToLower(val), "your-") {
			found = append(found, kv.label)
		} else {
			missing = append(missing, fmt.Sprintf("  %-30s %s", kv.env, kv.fallback))
		}
	}

	if len(found) == 0 {
		fmt.Println("╔══════════════════════════════════════════════════════════╗")
		fmt.Println("║  ⚠  No LLM provider API key configured!                ║")
		fmt.Println("║  The app will start but the chat agent won't work.     ║")
		fmt.Println("║                                                         ║")
		fmt.Println("║  Set at least one of these in your .env file:           ║")
		for _, m := range missing {
			fmt.Printf("║  %-55s║\n", m)
		}
		fmt.Println("║                                                         ║")
		fmt.Println("║  Example: DEEPSEEK_API_KEY=sk-your-real-key-here       ║")
		fmt.Println("╚══════════════════════════════════════════════════════════╝")
	} else {
		fmt.Printf("✓ Configured providers: %s\n", strings.Join(found, ", "))
	}
}

func runCLI(task string) {
	client, err := llm.NewClient()
	if err != nil {
		printSetupError(err)
		os.Exit(1)
	}

	registry, err := tools.NewRegistry("cli")
	if err != nil {
		printSetupError(err)
		os.Exit(1)
	}
	registry.SetLLMClient(client)
	ag := agent.New(client, registry)

	fmt.Println("SpinUI starting...")
	fmt.Printf("Task: %s\n", task)

	answer, err := ag.Run(context.Background(), task)
	if err != nil {
		slog.Error("Agent error", "error", err)
		os.Exit(1)
	}

	fmt.Println("\n=== Final Answer ===")
	fmt.Println(answer)
}

func printSetupError(err error) {
	slog.Error("Setup error", "error", err)
	fmt.Fprintln(os.Stderr, "\nQuick fix:")
	fmt.Fprintln(os.Stderr, "  1. Copy .env.example to .env")
	fmt.Fprintln(os.Stderr, "  2. Add your provider API key (DEEPSEEK_API_KEY by default)")
	fmt.Fprintln(os.Stderr, "  3. Run: go run .")
}

// stdinTaskGrace is how long we wait for piped input before assuming stdin is
// an idle pipe. Launchers (dev-server harnesses, service managers, `nohup`)
// attach a pipe that never carries data and never closes; without a deadline
// the scan below blocks forever and the web server never starts.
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
		// Nothing piped in — fall through to web mode. The goroutine stays
		// parked on the idle pipe for the life of the process, which is fine.
		return ""
	}
}
