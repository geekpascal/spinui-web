// Command spinui is a local coding agent with a terminal UI and a browser IDE.
//
//	spinui                 terminal UI for the current folder
//	spinui open [folder]   open a folder in the browser IDE
//	spinui web             start the browser IDE
//	spinui run "<task>"    run one task and exit
//	spinui setup           add API keys
//
// See `spinui help` for everything else.
package main

import (
	"fmt"
	"os"

	"spinui/internal/cli"
)

func main() {
	cli.LoadEnv()
	code := cli.Run(os.Args[1:])
	// A running IDE or terminal UI asked to switch to an updated spinui. Run
	// has finished its clean-up by now.
	if args := cli.RestartArgs(); args != nil {
		if err := cli.Restart(args); err != nil {
			fmt.Fprintf(os.Stderr, "✗ could not restart spinui: %v\n", err)
			code = 1
		}
	}
	os.Exit(code)
}
