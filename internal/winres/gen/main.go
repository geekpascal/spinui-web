// Command gen writes the .syso files that embed SpinUI's Windows manifest in
// spinui.exe. go generate runs it from the repository root (see main.go).
package main

import (
	"fmt"
	"os"

	"spinui/internal/winres"
)

func main() {
	for _, arch := range winres.Arches {
		obj, err := winres.Object(arch, winres.Manifest)
		if err == nil {
			err = os.WriteFile(winres.FileName(arch), obj, 0o644)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
