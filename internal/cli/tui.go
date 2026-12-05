package cli

import (
	"fmt"
	"os"
	"strings"

	"spinui/internal/llm"
	"spinui/internal/localrun"
	"spinui/internal/tui"
)

// resumeEnv passes a saved conversation to the spinui that /restart starts.
const resumeEnv = "SPINUI_RESUME_CONVERSATION"

func parseTUIArgs(args []string) (dir string, resume bool, err error) {
	dir = "."
	for _, a := range args {
		switch a {
		case "--resume", "-r":
			resume = true
		default:
			if strings.HasPrefix(a, "-") {
				return "", false, fmt.Errorf("unknown flag %s", a)
			}
			dir = a
		}
	}
	return dir, resume, nil
}

// cmdTUI opens the terminal UI on a folder (default: the current one).
func cmdTUI(args []string) int {
	dir, wantResume, err := parseTUIArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
		return 2
	}
	if len(localrun.ConfiguredProviders()) == 0 && os.Getenv("SPINUI_PROVIDER") == "" {
		fmt.Fprintf(os.Stderr, "\n  %s No model provider is configured yet.\n  Run %s to add an API key, then start %s again.\n\n",
			warnStyle.Render("!"), cmdStyle.Render("spinui setup"), cmdStyle.Render("spinui"))
		return 1
	}
	sess, err := localrun.Open(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
		return 1
	}
	// After /restart, the previous process handed its conversation over.
	var resumed []llm.Message
	if file := os.Getenv(resumeEnv); file != "" {
		os.Unsetenv(resumeEnv)
		if msgs, err := sess.RestoreConversation(file); err == nil {
			resumed = msgs
		}
	} else if wantResume {
		if msgs, err := sess.LoadSaved(); err == nil && len(msgs) > 0 {
			resumed = msgs
		}
	}
	err = tui.Run(sess, tui.Options{
		Version: Version,
		OpenURL: OpenBrowser,
		Resumed: resumed,
		Motion:  tui.MotionAllowed(os.Stdout),
		// A hand over the transcript's links, where the terminal shows one.
		Hyperlinks: tui.HyperlinksAllowed(os.Stdout),
		Restart: func(conversationFile string) {
			os.Setenv(resumeEnv, conversationFile)
			requestRestart(os.Args[1:])
		},
		OpenInBrowser: func(folder string) error {
			base, ok := findIDE(envPort(), lastPort())
			if !ok {
				return fmt.Errorf("the browser IDE is not running — start it in another terminal with `spinui open %s`", tildePath(folder))
			}
			url, err := requestLaunch(base, folder)
			if err != nil {
				return err
			}
			if !OpenBrowser(url) {
				return fmt.Errorf("open %s in your browser", url)
			}
			return nil
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
		return 1
	}
	return 0
}
