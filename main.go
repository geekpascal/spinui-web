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
	"os"

	"spinui/internal/cli"
)

func main() {
	cli.LoadEnv()
	os.Exit(cli.Run(os.Args[1:]))
}
