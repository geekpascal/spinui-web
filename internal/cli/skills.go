package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"spinui/internal/skills"
)

const skillsUsage = `Usage:
  spinui skills list
  spinui skills add <folder | git URL>
  spinui skills remove <name>

A skill is a folder with a SKILL.md — front matter with a name and a
description, then instructions. The agent loads a skill when a task matches
its description. Installed skills work in every project; a project can also
keep its own in .spinui/skills/.

Examples:
  spinui skills add ~/my-skills/release-notes
  spinui skills add https://github.com/anthropics/skills
`

// cmdSkills manages installed skills.
func cmdSkills(args []string) int {
	if len(args) == 0 {
		fmt.Print(skillsUsage)
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
		return 1
	}
	switch args[0] {
	case "list", "ls":
		cwd, _ := os.Getwd()
		printSkills(skills.Discover(cwd))
		return 0
	case "add", "install":
		if len(args) != 2 {
			fmt.Print(skillsUsage)
			return 2
		}
		src := args[1]
		if !strings.Contains(src, "://") && !strings.HasPrefix(src, "git@") && !strings.HasPrefix(src, "~/") {
			if abs, err := filepath.Abs(src); err == nil {
				src = abs
			}
		}
		installed, err := skills.Install(src)
		if err != nil {
			return fail(err)
		}
		for _, sk := range installed {
			fmt.Printf("%s installed %s %s\n", okStyle.Render("✓"), boldStyle.Render(sk.Name), mutedStyle.Render("— "+sk.Description))
		}
		return 0
	case "remove", "rm":
		if len(args) != 2 {
			fmt.Print(skillsUsage)
			return 2
		}
		if err := skills.Remove(args[1]); err != nil {
			return fail(err)
		}
		fmt.Printf("%s removed %s\n", okStyle.Render("✓"), args[1])
		return 0
	}
	fmt.Print(skillsUsage)
	return 2
}

func printSkills(list []skills.Skill) {
	dir, _ := skills.GlobalDir()
	fmt.Printf("\n  %s  %s\n\n", brandStyle.Render("Skills"), mutedStyle.Render(tildePath(dir)))
	if len(list) == 0 {
		fmt.Printf("  None yet. Add one with %s\n\n", cmdStyle.Render("spinui skills add <folder | git URL>"))
		return
	}
	for _, sk := range list {
		scope := mutedStyle.Render("all projects")
		if sk.Scope == "project" {
			scope = warnStyle.Render("this project")
		}
		fmt.Printf("  %s %-24s %s\n    %s\n", okStyle.Render("●"), sk.Name, scope, mutedStyle.Render(sk.Description))
	}
	fmt.Println()
}
