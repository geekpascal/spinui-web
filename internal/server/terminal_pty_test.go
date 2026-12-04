package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

// ptyTest is a SpinUI server with one project, whose terminals run shell.
type ptyTest struct {
	t       *testing.T
	s       *Server
	url     string
	session string
	project string
	root    string
}

func newPTYTest(t *testing.T, shell string) *ptyTest {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("these tests drive bash and zsh")
	}
	path, err := exec.LookPath(shell)
	if err != nil {
		t.Skipf("no %s here", shell)
	}
	// The shell reads no startup files of the person running the tests.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ZDOTDIR", "")
	t.Setenv("SHELL", path)
	t.Setenv("BASH_SILENCE_DEPRECATION_WARNING", "1")
	session, project := newPreviewProject(t, map[string]string{"README.md": "hi\n", "web/index.html": "<p>hi</p>\n"})
	s := New("0")
	t.Cleanup(s.ptys.stopAll)
	reg, err := s.getRegistry(session)
	if err != nil {
		t.Fatal(err)
	}
	root, err := reg.ProjectAbsPath(project)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(s.handleTerminalPTY))
	t.Cleanup(srv.Close)
	return &ptyTest{t: t, s: s, url: "ws" + strings.TrimPrefix(srv.URL, "http"), session: session, project: project, root: root}
}

// ptyConn is a page's socket to one shell: all the output it got, and the
// JSON messages.
type ptyConn struct {
	t  *testing.T
	ws *websocket.Conn

	mu     sync.Mutex
	output strings.Builder
	msgs   []map[string]any
	closed bool
}

type ptyTestFrame struct {
	binary bool
	data   []byte
}

var ptyTestCodec = websocket.Codec{
	Marshal: func(v any) ([]byte, byte, error) {
		b, err := json.Marshal(v)
		return b, websocket.TextFrame, err
	},
	Unmarshal: func(data []byte, payloadType byte, v any) error {
		f := v.(*ptyTestFrame)
		f.binary = payloadType == websocket.BinaryFrame
		f.data = append([]byte(nil), data...)
		return nil
	},
}

func (pt *ptyTest) dial(id string) *ptyConn {
	pt.t.Helper()
	q := url.Values{"session": {pt.session}, "project": {pt.project}, "cols": {"80"}, "rows": {"24"}}
	if id != "" {
		q.Set("id", id)
	}
	ws, err := websocket.Dial(pt.url+"/api/terminal/pty?"+q.Encode(), "", "http://localhost/")
	if err != nil {
		pt.t.Fatal(err)
	}
	c := &ptyConn{t: pt.t, ws: ws}
	pt.t.Cleanup(func() { ws.Close() })
	go func() {
		for {
			var f ptyTestFrame
			if err := ptyTestCodec.Receive(ws, &f); err != nil {
				c.mu.Lock()
				c.closed = true
				c.mu.Unlock()
				return
			}
			c.mu.Lock()
			if f.binary {
				c.output.Write(f.data)
			} else {
				var m map[string]any
				_ = json.Unmarshal(f.data, &m)
				// Where in the output it came, for "live".
				m["at"] = c.output.Len()
				c.msgs = append(c.msgs, m)
			}
			c.mu.Unlock()
		}
	}()
	return c
}

func (c *ptyConn) send(v any) {
	c.t.Helper()
	if err := ptyTestCodec.Send(c.ws, v); err != nil {
		c.t.Fatal(err)
	}
}

func (c *ptyConn) input(s string) { c.send(map[string]string{"type": "input", "data": s}) }

func (c *ptyConn) out() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.output.String()
}

// waitFor waits for ok, failing the test with what after 15s.
func (c *ptyConn) waitFor(what string, ok func() bool) {
	c.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			c.t.Fatalf("waited 15s for %s; the output:\n%q\nmessages: %v", what, c.out(), c.messages())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (c *ptyConn) waitOutput(s string) {
	c.t.Helper()
	c.waitFor(strconv.Quote(s), func() bool { return strings.Contains(c.out(), s) })
}

func (c *ptyConn) messages() []map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]map[string]any(nil), c.msgs...)
}

// message waits for the first message of type typ.
func (c *ptyConn) message(typ string) map[string]any {
	c.t.Helper()
	var found map[string]any
	c.waitFor("a "+typ+" message", func() bool {
		for _, m := range c.messages() {
			if m["type"] == typ {
				found = m
				return true
			}
		}
		return false
	})
	return found
}

func (c *ptyConn) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// The marks shell integration puts around a command (OSC 633).
func commandStarted(line string) string { return "\x1b]633;E;" + line + "\x07\x1b]633;C\x07" }
func commandEnded(code int) string      { return "\x1b]633;D;" + strconv.Itoa(code) + "\x07" }
func promptIn(dir string) string        { return "\x1b]633;P;Cwd=" + dir + "\x07" }

// A terminal is a real shell in the project folder: a command that asks a
// question gets its answer.
func TestTerminalShellAnswersAPrompt(t *testing.T) {
	pt := newPTYTest(t, "bash")
	c := pt.dial("")
	hello := c.message("hello")
	if hello["shell"] != "bash" || hello["integration"] != true || hello["attached"] != false {
		t.Fatalf("hello = %v, want a new bash with shell integration", hello)
	}
	if hello["root"] != filepath.ToSlash(pt.root) {
		t.Fatalf("hello root = %v, want %s", hello["root"], pt.root)
	}
	c.waitOutput(promptIn(pt.root))

	// The question is built by printf, so it can't be the echo of the
	// typed line.
	c.input(`read -p "$(printf 'Na%s? ' me)" name; echo "hi-$name-end"` + "\r")
	c.waitOutput("Name? ")
	c.input("Ada\r")
	c.waitOutput("hi-Ada-end")
	c.waitOutput(commandEnded(0))
}

// Shell integration marks where each command starts and how it ended, and
// the folder the next one runs in, in bash and in zsh.
func TestTerminalShellMarksCommands(t *testing.T) {
	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			pt := newPTYTest(t, shell)
			c := pt.dial("")
			if hello := c.message("hello"); hello["integration"] != true {
				t.Fatalf("hello = %v, want shell integration", hello)
			}
			c.waitOutput(promptIn(pt.root))

			c.input("false\r")
			c.waitOutput(commandStarted("false"))
			c.waitOutput(commandEnded(1))

			c.input("cd web && true\r")
			c.waitOutput(commandStarted("cd web && true"))
			c.waitOutput(commandEnded(0))
			c.waitOutput(promptIn(filepath.Join(pt.root, "web")))

			// An empty line runs nothing, so nothing ends.
			before := strings.Count(c.out(), "\x1b]633;D;")
			c.input("\r")
			c.input("echo done-$((6*7))\r")
			c.waitOutput("done-42")
			c.waitOutput(commandStarted("echo done-$((6*7))"))
			c.waitFor("the echo to end", func() bool { return strings.Count(c.out(), "\x1b]633;D;") == before+1 })
		})
	}
}

func TestTerminalShellResizes(t *testing.T) {
	pt := newPTYTest(t, "bash")
	c := pt.dial("")
	c.waitOutput(promptIn(pt.root))
	c.send(map[string]any{"type": "resize", "cols": 101, "rows": 33})
	c.input("stty size\r")
	c.waitOutput("33 101")
}

// The shell outlives the page's socket: reconnecting with its id gets the
// output again, then the live shell. A second page takes the shell over.
func TestTerminalShellSurvivesReconnect(t *testing.T) {
	pt := newPTYTest(t, "bash")
	first := pt.dial("")
	id, _ := first.message("hello")["id"].(string)
	first.waitOutput(promptIn(pt.root))
	first.input("echo before-$((40+2))\r")
	first.waitOutput("before-42")
	first.ws.Close()
	first.waitFor("the server to see the page go", func() bool {
		p := pt.s.ptys.get(id)
		return p != nil && p.detachedFor() > 0
	})

	again := pt.dial(id)
	hello := again.message("hello")
	if hello["id"] != id || hello["attached"] != true {
		t.Fatalf("hello = %v, want the same shell (%s) reattached", hello, id)
	}
	live := again.message("live")
	if at := live["at"].(int); !strings.Contains(again.out()[:at], "before-42") {
		t.Fatalf("the replay before live has no earlier output:\n%q", again.out()[:at])
	}
	again.input("echo after-$((1+1))\r")
	again.waitOutput("after-2")

	other := pt.dial(id)
	other.message("live")
	again.message("taken")
	again.waitFor("the taken-over socket to close", again.isClosed)

	// An id whose shell is gone starts a new shell, and says so.
	gone := pt.dial("pty-gone")
	if hello := gone.message("hello"); hello["restarted"] != true || hello["id"] == "pty-gone" {
		t.Fatalf("hello = %v, want a new shell that says the old one ended", hello)
	}
}

// A Run button's command gets the old terminal's check before it's typed,
// and runs from the folder it names.
func TestTerminalRunButtonChecksTheCommand(t *testing.T) {
	pt := newPTYTest(t, "bash")
	c := pt.dial("")
	c.waitOutput(promptIn(pt.root))

	c.send(map[string]any{"type": "run", "command": "sudo rm -rf /"})
	if msg := c.message("error"); !strings.Contains(msg["text"].(string), "not allowed") {
		t.Fatalf("error = %v, want the command refused", msg)
	}
	if strings.Contains(c.out(), "sudo") {
		t.Fatalf("the refused command was typed:\n%q", c.out())
	}

	c.send(map[string]any{"type": "run", "command": "echo ran-$((2+3))", "cwd": "web"})
	c.waitOutput("ran-5")
	c.waitOutput(promptIn(filepath.Join(pt.root, "web")))

	c.send(map[string]any{"type": "run", "command": "true", "cwd": "missing"})
	c.waitFor("the missing folder refused", func() bool {
		for _, m := range c.messages() {
			if m["type"] == "error" && strings.Contains(m["text"].(string), "no folder missing") {
				return true
			}
		}
		return false
	})
}

// Closing a terminal ends its shell and the command running in it; a shell
// that exits on its own says how.
func TestTerminalCloseEndsTheShell(t *testing.T) {
	pt := newPTYTest(t, "bash")
	c := pt.dial("")
	id, _ := c.message("hello")["id"].(string)
	c.waitOutput(promptIn(pt.root))
	c.input(`sh -c 'echo "pid=$$"; exec sleep 1000'` + "\r")
	c.waitFor("the sleep's pid", func() bool { return regexp.MustCompile(`pid=\d+`).MatchString(c.out()) })
	pid, _ := strconv.Atoi(strings.TrimPrefix(regexp.MustCompile(`pid=\d+`).FindString(c.out()), "pid="))

	// A shell left alone keeps running while it runs something (a dev
	// server), however long it has had no page.
	p := pt.s.ptys.get(id)
	c.ws.Close()
	c.waitFor("the page to go", func() bool { return p.detachedFor() > 0 })
	p.mu.Lock()
	p.detachedAt = time.Now().Add(-2 * ptyDetachedLinger)
	p.mu.Unlock()
	if !p.runningJob() || p.reapable() {
		t.Fatalf("a long-detached shell running sleep: runningJob %v, reapable %v; want it kept", p.runningJob(), p.reapable())
	}
	c = pt.dial(id)
	c.message("live")

	rec := httptest.NewRecorder()
	pt.s.handleTerminalClose(rec, httptest.NewRequest(http.MethodPost, "/api/terminal/close?id="+id, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("close: status %d %s", rec.Code, rec.Body.String())
	}
	c.message("exit")
	c.waitFor("the shell to be forgotten", func() bool { return pt.s.ptys.get(id) == nil })
	c.waitFor("the sleep to end", func() bool { return !processAlive(pid) })

	d := pt.dial("")
	d.waitOutput(promptIn(pt.root))
	idle := pt.s.ptys.get(d.message("hello")["id"].(string))
	d.ws.Close()
	d.waitFor("the page to go", func() bool { return idle.detachedFor() > 0 })
	idle.mu.Lock()
	idle.detachedAt = time.Now().Add(-2 * ptyDetachedLinger)
	idle.mu.Unlock()
	if idle.runningJob() || !idle.reapable() {
		t.Fatalf("a long-detached idle shell: runningJob %v, reapable %v; want it reaped", idle.runningJob(), idle.reapable())
	}
	d = pt.dial(idle.id)
	d.message("live")
	d.input("exit 3\r")
	if code := d.message("exit")["code"]; code != float64(3) {
		t.Fatalf("exit code = %v, want 3", code)
	}
}

func processAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// Signal 0 checks the process exists. A zombie isn't running anything.
	if p.Signal(syscall.Signal(0)) != nil {
		return false
	}
	out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return !strings.HasPrefix(strings.TrimSpace(string(out)), "Z")
}
