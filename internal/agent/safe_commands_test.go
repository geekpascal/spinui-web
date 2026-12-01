package agent

import (
	"runtime"
	"testing"
)

func TestIsSafeReadOnlyCommand(t *testing.T) {
	safe := []string{
		"git status",
		"git diff --stat",
		"git log -n 10 --oneline",
		"git show HEAD",
		"git branch -a",
		"git branch --show-current",
		"git remote -v",
		"git tag --list",
		"git --no-pager log -n 5",
		"cd app && git status",
		"ls -la | head -n 20",
		"rg \"TODO\" internal/ | wc -l",
		"go version",
		"go env GOPATH",
		"node --version",
		"python3 --version",
	}
	if runtime.GOOS != "windows" {
		// cmd.exe quotes differently, so Windows refuses any > or <.
		safe = append(safe, `grep "a > b" file.txt`) // '>' inside quotes is a search pattern, not redirection
	}
	for _, cmd := range safe {
		if !isSafeReadOnlyCommand(cmd) {
			t.Errorf("expected %q to be auto-allowed as read-only", cmd)
		}
	}

	unsafe := []string{
		"",
		"cd app",
		"rm -rf dist",
		"npm test",
		"go test ./...",
		"git commit -m 'msg'",
		"git checkout main",
		"git branch new-branch",
		"git branch -D feature",
		"git tag v1.0.0",
		"git -c core.fsmonitor=evil status",
		"git diff --output=patch.txt",
		"git diff --no-index a b",
		"rg --pre=sh foo .",
		"git status > status.txt",
		"echo secret > .env",
		"ls && rm foo.txt",
		"ls $(whoami)",
		"ls `whoami`",
		"ls &",
		"sort -o file.txt file.txt",
		"go env -w GOPROXY=evil",
		"FOO=bar ls",
		"./script.sh",
		"cat foo\nrm bar",
	}
	for _, cmd := range unsafe {
		if isSafeReadOnlyCommand(cmd) {
			t.Errorf("expected %q to REQUIRE approval, not be auto-allowed", cmd)
		}
	}
}

func TestIsSafeReadOnlyCommandOptOut(t *testing.T) {
	t.Setenv("SPINUI_PROMPT_READONLY", "1")
	if isSafeReadOnlyCommand("git status") {
		t.Fatal("SPINUI_PROMPT_READONLY=1 should force approval even for git status")
	}
}

// Commands that look read-only but write a file, run another program or read
// an environment variable must still ask.
func TestSafeReadOnlyCommandRefusesHiddenWritesAndPrograms(t *testing.T) {
	unsafe := []string{
		"uniq /dev/null main.go",                      // second operand is an output file
		"uniq notes.txt main.go",                      //
		"sort -ro main.go notes.txt",                  // -o bundled after -r
		"sort --outp=main.go notes.txt",               // abbreviated --output
		"sort -S 1 --compress-program=sh payload.txt", // runs sh on the data
		"sort -T . notes.txt",                         // temp files in the project
		"tree -o main.go",                             // writes the listing
		"tree -R -H .",                                // writes 00Tree.html files
		"file -C -m notes.txt",                        // compiles magic into the folder
		`echo "a\\" > main.go '"'\'`,                  // quoting trick hiding a redirect
		`echo a\>b`,                                   // backslashes are refused outright
		"echo $ANTHROPIC_API_KEY",                     // leaks a secret into the chat
		`echo "$HOME"`,                                //
		"git log --outp=log.txt",                      // abbreviated --output
		"git format-patch -o out HEAD~1",              //
		"git remote show origin",                      // contacts the remote
		"go env --w GOPROXY=evil",                     // Go's flag package reads --w as -w
		"rg --hostname-bin=sh foo",                    // runs a program
		"rg --pre-glob '*' --pre sh foo",              //
		"(rm main.go)",                                //
		"ls; (rm main.go)",                            //
	}
	for _, cmd := range unsafe {
		if isSafeReadOnlyCommand(cmd) {
			t.Errorf("expected %q to REQUIRE approval, not be auto-allowed", cmd)
		}
	}

	safe := []string{
		"sort -rn counts.txt",
		"sort -k2 -t , data.csv",
		"sort --key=2 --reverse data.csv",
		"cat words.txt | sort | uniq -c",
		"uniq -c words.txt",
		"tree -L 2 -I node_modules",
		"tree -a --dirsfirst src",
		"file -b main.go",
		`grep -n 'end$' main.go`,
		"git log --oneline -n 5",
		"git remote get-url origin",
		"go env GOPATH GOMODCACHE",
	}
	for _, cmd := range safe {
		if !isSafeReadOnlyCommand(cmd) {
			t.Errorf("expected %q to be auto-allowed as read-only", cmd)
		}
	}
}

// A command the checker can't vouch for always waits for the user; a blocked
// one never reaches the approval card (the tool says why it won't run).
func TestCommandNeedsApproval(t *testing.T) {
	reg, _ := newTestRegistry(t, "app")
	reg.SetActiveProject("app")
	cases := map[string]bool{
		`{"command":"ls -la"}`:            false, // read-only, runs without asking
		`{"command":"go test ./..."}`:     true,  // the usual approval
		`{"command":"brew install jq"}`:   true,  // the checker can't vouch for brew
		`{"command":"cat /etc/hosts"}`:    true,  // outside the project
		`{"command":"sudo rm -rf build"}`: false, // blocked: never runs, nothing to ask
	}
	for args, want := range cases {
		if got := commandNeedsApproval(reg, args); got != want {
			t.Errorf("commandNeedsApproval(%s) = %v, want %v", args, got, want)
		}
	}
}
