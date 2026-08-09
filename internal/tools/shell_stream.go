package tools

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os/exec"
	"runtime"
	"strings"
	"sync"
)

// ShellChunk is one piece of output from a running command.
//
// Progress writes are the reason this is not simply a string. Tools like pip,
// npm and curl redraw a single status line by writing it again after a
// carriage return, never a newline. Treating those as ordinary lines turns one
// progress bar into hundreds of stale rows, so they are flagged and the
// consumer overwrites the previous chunk instead of appending.
type ShellChunk struct {
	Stream   string // "stdout" | "stderr"
	Text     string
	Progress bool // redraw of the previous chunk rather than a new line
}

// chunkFlushThreshold forces output that carries no line break at all — a
// prompt, or a tool drawing with escape codes only — to surface instead of
// sitting in the scanner until the process exits.
const chunkFlushThreshold = 8 << 10

// ShellStream is a command running in the background with its output
// delivered as it is produced.
type ShellStream struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc

	done chan struct{}
	once sync.Once

	mu     sync.Mutex
	result Result
}

// StartShellCommand runs a command in the project workspace and streams its
// output to onChunk as it arrives.
//
// Unlike RunShellCommand this does not wait for the process to exit or impose
// a deadline: the terminal has to be able to run a dev server, which by design
// never returns. Callers own the lifetime and stop it with Kill.
func (r *Registry) StartShellCommand(command, cwd string, onChunk func(ShellChunk)) (*ShellStream, error) {
	return startShellCommand(r.workspace, command, cwd, r.ActiveProjectName(), onChunk)
}

func startShellCommand(ws *Workspace, command, cwdRel, defaultProject string, onChunk func(ShellChunk)) (*ShellStream, error) {
	command = strings.TrimSpace(command)
	if strings.TrimSpace(cwdRel) == "" && strings.TrimSpace(defaultProject) != "" && ws.ProjectExists(defaultProject) {
		cwdRel = defaultProject
	}
	command = stripRedundantCd(command, cwdRel)

	cwdAbs, err := validateShellCommand(ws, command, cwdRel)
	if err != nil {
		return nil, err
	}

	execCommand := command
	if runtime.GOOS == "windows" {
		execCommand = ensurePowerShellUTF8(rewriteWindowsUnixAliases(command))
	}

	ctx, cancel := context.WithCancel(context.Background())
	cmd := newShellCommand(ctx, execCommand)
	cmd.Dir = cwdAbs
	cmd.Env = colorEnv()

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		return nil, err
	}

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}

	stream := &ShellStream{cmd: cmd, cancel: cancel, done: make(chan struct{})}

	var pumps sync.WaitGroup
	pumps.Add(2)
	go func() {
		defer pumps.Done()
		pumpShellOutput(stdout, "stdout", onChunk)
	}()
	go func() {
		defer pumps.Done()
		pumpShellOutput(stderr, "stderr", onChunk)
	}()

	go func() {
		pumps.Wait() // drain the pipes before reporting the exit
		waitErr := cmd.Wait()
		cancel()

		res := Result{}
		if waitErr != nil {
			res.ExitCode = -1
			var exitErr *exec.ExitError
			if errors.As(waitErr, &exitErr) {
				res.ExitCode = exitErr.ExitCode()
			} else {
				res.Error = waitErr.Error()
			}
		}
		stream.mu.Lock()
		stream.result = res
		stream.mu.Unlock()
		close(stream.done)
	}()

	return stream, nil
}

// Done is closed once the command has exited and all its output delivered.
func (s *ShellStream) Done() <-chan struct{} { return s.done }

// Result reports how the command finished. Only meaningful after Done closes.
func (s *ShellStream) Result() Result {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.result
}

// Kill stops the command and everything it started.
//
// The shell we spawn is only a wrapper: killing it would leave `python run.py`
// running and holding its port, so the whole tree goes.
func (s *ShellStream) Kill() {
	s.once.Do(func() {
		killProcessTree(s.cmd)
		s.cancel()
	})
}

// pumpShellOutput reads one pipe and hands each chunk to onChunk.
func pumpShellOutput(r io.Reader, streamName string, onChunk func(ShellChunk)) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	scanner.Split(scanTerminalChunks)
	for scanner.Scan() {
		raw := scanner.Text()
		progress := strings.HasSuffix(raw, "\r")
		text := strings.TrimRight(raw, "\r\n")
		if text == "" && !progress {
			onChunk(ShellChunk{Stream: streamName, Text: ""})
			continue
		}
		onChunk(ShellChunk{Stream: streamName, Text: text, Progress: progress})
	}
}

// scanTerminalChunks splits output on newlines *and* bare carriage returns, so
// a progress line being redrawn in place reaches the UI while the command is
// still running rather than arriving as one dump at the end.
func scanTerminalChunks(data []byte, atEOF bool) (int, []byte, error) {
	for i := 0; i < len(data); i++ {
		switch data[i] {
		case '\n':
			return i + 1, data[:i+1], nil
		case '\r':
			// "\r\n" is a single line break, not a redraw — but we need the
			// next byte to tell the two apart.
			if i+1 < len(data) {
				if data[i+1] == '\n' {
					return i + 2, data[:i+2], nil
				}
				return i + 1, data[:i+1], nil
			}
			if atEOF {
				return i + 1, data[:i+1], nil
			}
			return 0, nil, nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	// Output with no break at all still has to appear eventually.
	if !atEOF && len(data) >= chunkFlushThreshold {
		return len(data), data, nil
	}
	return 0, nil, nil
}
