package cli

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
	"github.com/muesli/termenv"
	"golang.org/x/term"

	"spinui/internal/tui"
)

// The brand blend, violet to cyan, shared with the installers.
var (
	brandFrom, _ = colorful.Hex("#A78BFA")
	brandTo, _   = colorful.Hex("#22D3EE")
)

// downloadBar draws one live line while a download runs: a gradient bar, the
// size so far, the speed and the percentage. It fits the line to the
// terminal so it never wraps, and redraws ten times a second, data or not,
// so the spinner keeps turning while it connects.
type downloadBar struct {
	w      io.Writer
	label  string
	filled []string // the bar's cells in the brand blend
	empty  string
	short  bool // only room for the percentage

	mu          sync.Mutex
	start       time.Time
	first       time.Time // when the first byte came: the speed is timed from there
	drawn       time.Time
	done, total int64
	frame       int
	stopped     bool
}

func newDownloadBar(w io.Writer, label string) *downloadBar {
	width := 80
	if f, ok := w.(*os.File); ok {
		if cols, _, err := term.GetSize(int(f.Fd())); err == nil && cols > 0 {
			width = cols
		}
	}
	b := &downloadBar{w: w, label: label, start: time.Now(), empty: mutedStyle.Render("─")}
	// "  ⠋ <label>  <bar>  10.0 MB / 10.0 MB · 10.0 MB/s · 100%", and a
	// spare column; when that leaves too little bar, just the percentage.
	cells := width - len([]rune(label)) - 46
	if cells < 12 {
		cells, b.short = width-len([]rune(label))-15, true
	}
	cells = min(max(cells, 8), 30)
	for k := 0; k < cells; k++ {
		c := brandFrom.BlendLab(brandTo, float64(k)/float64(cells-1)).Clamped().Hex()
		b.filled = append(b.filled, lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render("━"))
	}
	return b
}

// animate redraws the bar ten times a second until finish or clear.
func (b *downloadBar) animate() {
	go func() {
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for range tick.C {
			b.mu.Lock()
			if b.stopped {
				b.mu.Unlock()
				return
			}
			b.draw(time.Now(), true)
			b.mu.Unlock()
		}
	}()
}

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// update records progress: DONE bytes of TOTAL, which is 0 when unknown.
func (b *downloadBar) update(done, total int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped {
		return
	}
	now := time.Now()
	b.done, b.total = done, total
	if done > 0 && b.first.IsZero() {
		b.first = now
	}
	b.draw(now, false)
}

// draw writes the line, at most ten times a second unless it's a tick or
// the last bytes. The caller holds b.mu.
func (b *downloadBar) draw(now time.Time, tick bool) {
	done, total := b.done, b.total
	if !tick && now.Sub(b.drawn) < 100*time.Millisecond && (total == 0 || done < total) {
		return
	}
	b.drawn = now
	b.frame++

	cells := len(b.filled)
	var bar strings.Builder
	n := 0
	if total > 0 {
		n = int(min(done*int64(cells)/total, int64(cells)))
	}
	for k := 0; k < cells; k++ {
		if k < n || (total == 0 && (k+cells-b.frame%cells)%cells < 6) {
			bar.WriteString(b.filled[k])
		} else {
			bar.WriteString(b.empty)
		}
	}
	stats := humanBytes(done)
	if total > 0 {
		stats = fmt.Sprintf("%s / %s", humanBytes(done), humanBytes(total))
	}
	if secs := now.Sub(b.first).Seconds(); !b.first.IsZero() && secs > 0.3 {
		stats += " · " + humanBytes(int64(float64(done)/secs)) + "/s"
	}
	if total > 0 {
		stats += fmt.Sprintf(" · %d%%", done*100/total)
	}
	if done == 0 {
		stats = "Connecting…"
	}
	if b.short {
		stats = humanBytes(done)
		if total > 0 {
			stats = fmt.Sprintf("%d%%", done*100/total)
		}
	}
	// The spinner's colour sweeps along the blend and back, as in the installers.
	p := b.frame % 16
	if p > 8 {
		p = 16 - p
	}
	shimmer := brandFrom.BlendLab(brandTo, float64(p)/8).Clamped().Hex()
	spin := lipgloss.NewStyle().Foreground(lipgloss.Color(shimmer)).Render(spinnerFrames[b.frame%len(spinnerFrames)])
	fmt.Fprintf(b.w, "\r\033[K  %s %s  %s  %s", spin, b.label, bar.String(), mutedStyle.Render(stats))
}

// stop ends the animation; it reports whether the bar was still running.
func (b *downloadBar) stop() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	was := !b.stopped
	b.stopped = true
	return was
}

// finish replaces the bar with "✓ Downloaded <size> in <time>".
func (b *downloadBar) finish(done int64) {
	b.stop()
	fmt.Fprintf(b.w, "\r\033[K  %s Downloaded %s in %s\n", okStyle.Render("✓"), humanBytes(done), shortDuration(time.Since(b.start)))
}

// clear removes the bar, for an error to take its place.
func (b *downloadBar) clear() {
	b.stop()
	fmt.Fprint(b.w, "\r\033[K")
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func shortDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return d.Round(time.Second).String()
}

// printBanner is `spinui version --banner`: the wordmark the installers show
// once SpinUI is installed. Older releases ignore --banner and print their
// version, so installers can call it on any version.
func printBanner() {
	width, height := 80, 24
	if w, h, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 {
		width, height = w, h
	}
	// The intro moves the cursor, which a Windows console only takes with
	// its terminal sequences turned on.
	motion := tui.MotionAllowed(os.Stdout)
	if motion {
		if restore, err := termenv.EnableVirtualTerminalProcessing(termenv.NewOutput(os.Stdout)); err != nil {
			motion = false
		} else {
			defer restore()
		}
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	if !showBanner(os.Stdout, isTerminal(os.Stdout), motion, width, height, stop) {
		os.Exit(130)
	}
}

// showBanner writes the banner: plain text when out isn't a terminal, the
// mark when the terminal can't take motion or has no room for the intro,
// otherwise the intro, redrawn in place, ending on that same mark. It's
// false when stop came first.
func showBanner(out io.Writer, terminal, motion bool, width, height int, stop <-chan os.Signal) bool {
	if !terminal {
		fmt.Fprintf(out, "SpinUI %s\n", Version)
		return true
	}
	b := tui.NewBanner(width, boldStyle.Render(Version)+" "+mutedStyle.Render("· the open-source coding agent for your terminal and your browser"))
	if !motion || !b.Animated() || height <= b.Height() {
		fmt.Fprint(out, b.Still())
		return true
	}
	return playBanner(out, b, stop, time.Now)
}

// playBanner plays the banner's intro in place: it makes room for it, draws
// each frame over the last with the cursor hidden, and ends by drawing the
// still banner there and showing the cursor again, stopped or not.
func playBanner(out io.Writer, b *tui.Banner, stop <-chan os.Signal, now func() time.Time) bool {
	h := b.Height()
	top := fmt.Sprintf("\x1b[%dA\r", h-1)
	fmt.Fprint(out, "\x1b[?25l"+strings.Repeat("\n", h-1))
	tick := time.NewTicker(tui.IntroFrame)
	defer tick.Stop()
	start := now()
	finished := true
play:
	for {
		t := now().Sub(start)
		if t >= tui.IntroLength {
			break
		}
		fmt.Fprint(out, top+strings.ReplaceAll(b.Frame(t), "\n", "\r\n"))
		select {
		case <-tick.C:
		case <-stop:
			finished = false
			break play
		}
	}
	fmt.Fprint(out, top+"\x1b[J"+b.Still()+"\x1b[?25h")
	return finished
}
