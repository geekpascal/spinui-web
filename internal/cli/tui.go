package cli

import (
	"fmt"
	"os"

	"spinui/internal/localrun"
	"spinui/internal/tui"
)

// cmdTUI opens the terminal UI on a folder (default: the current one).
func cmdTUI(args []string) int {
	dir := "."
	if len(args) > 0 {
		dir = args[0]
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
	err = tui.Run(sess, tui.Options{
		Version: Version,
		OpenInBrowser: func(folder string) error {
			base := "http://127.0.0.1:" + envPort()
			if !serverIsSpinUI(base) {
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
