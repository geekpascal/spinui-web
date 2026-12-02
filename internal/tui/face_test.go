package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func plainFace(m *model, now time.Time) string { return ansi.Strip(m.faceView(now)) }

// The header's ◆ is now a two-cell face that reacts to the agent.
func TestFaceMoods(t *testing.T) {
	t.Setenv("SPINUI_NO_ANIMATION", "")
	t.Setenv("NO_COLOR", "")
	m := newTestModel(t)
	now := m.faceEpoch.Add(time.Second) // away from any blink

	if got := plainFace(m, now); got != "◕◕" {
		t.Errorf("idle face = %q, want ◕◕", got)
	}
	if !strings.Contains(ansi.Strip(m.headerView()), "◕◕ SpinUI") {
		t.Errorf("header lacks the face: %q", ansi.Strip(m.headerView()))
	}

	m.running = true
	if got := plainFace(m, now); got != "◕◕" {
		t.Errorf("working face = %q", got)
	}
	m.thinking = &block{kind: kindReasoning}
	if got := plainFace(m, now); got != "◓◓" {
		t.Errorf("thinking face = %q, want ◓◓", got)
	}
	m.thinking = nil
	m.pending = &approvalRequest{kind: approveCommand}
	if got := plainFace(m, now); got != "◉◉" {
		t.Errorf("approval face = %q, want ◉◉", got)
	}
	m.pending, m.running = nil, false

	m.finishRun(runDoneMsg{run: m.runID})
	if got := plainFace(m, time.Now()); got != "^^" {
		t.Errorf("face just after a task = %q, want ^^", got)
	}
	if got := plainFace(m, time.Now().Add(faceDoneFor+time.Second)); got == "^^" {
		t.Errorf("done face never goes back to idle")
	}
	m.finishRun(runDoneMsg{run: m.runID, err: errors.New("boom")})
	if got := plainFace(m, time.Now()); got != "××" {
		t.Errorf("face after an error = %q, want ××", got)
	}
}

func TestFaceBlinksAndSleepsWhenIdle(t *testing.T) {
	t.Setenv("SPINUI_NO_ANIMATION", "")
	t.Setenv("NO_COLOR", "")
	m := newTestModel(t)
	if got := plainFace(m, m.faceEpoch.Add(idleBlinkGap-blinkDuration/2)); got != "--" {
		t.Errorf("idle face mid-blink = %q, want --", got)
	}
	// Idle: it sleeps until the next glance or blink, never a busy loop.
	for at := time.Duration(0); at < idleBlinkGap; at += 100 * time.Millisecond {
		if d := m.nextFaceTick(m.faceEpoch.Add(at)); d <= 0 {
			t.Fatalf("idle face at %v schedules a tick in %v", at, d)
		}
	}
	if d := m.nextFaceTick(m.faceEpoch.Add(4500 * time.Millisecond)); d <= faceFastTick {
		t.Errorf("idle face between glances wakes again in %v", d)
	}
	m.running = true
	if d := m.nextFaceTick(time.Now()); d != faceFastTick {
		t.Errorf("working face ticks every %v, want %v", d, faceFastTick)
	}
}

func TestFaceStillWithoutAnimation(t *testing.T) {
	t.Setenv("SPINUI_NO_ANIMATION", "1")
	m := newTestModel(t)
	if cmd := m.kickFace(); cmd != nil {
		t.Error("the face ticks with SPINUI_NO_ANIMATION=1")
	}
	if got := plainFace(m, m.faceEpoch.Add(idleBlinkGap-blinkDuration/2)); got != "◕◕" {
		t.Errorf("still face blinked: %q", got)
	}
}

// The pill is two cells wide in every mood, light or dark: the same footprint
// as the "◆ " it replaced.
func TestFaceIsTwoCells(t *testing.T) {
	t.Setenv("SPINUI_NO_ANIMATION", "")
	t.Setenv("NO_COLOR", "")
	for _, dark := range []bool{false, true} {
		m := newTestModel(t)
		m.r.dark = dark
		for _, set := range []func(){
			func() {},
			func() { m.running = true },
			func() { m.pending = &approvalRequest{kind: approveCommand} },
			func() { m.pending, m.running = nil, false; m.faceErrorAt = time.Now() },
		} {
			set()
			if w := ansi.StringWidth(m.faceView(time.Now())); w != 2 {
				t.Errorf("face is %d cells wide, want 2", w)
			}
		}
	}
}

func TestFaceGlancesWhenIdle(t *testing.T) {
	t.Setenv("SPINUI_NO_ANIMATION", "")
	t.Setenv("NO_COLOR", "")
	m := newTestModel(t)
	for at, want := range map[time.Duration]string{
		1 * time.Second:         "◕◕",
		2300 * time.Millisecond: "◐◐",
		3600 * time.Millisecond: "◑◑",
		5 * time.Second:         "◕◕",
	} {
		if got := plainFace(m, m.faceEpoch.Add(at)); got != want {
			t.Errorf("idle face at %v = %q, want %q", at, got, want)
		}
	}
	// It wakes for the glance edges, not continuously.
	if d := m.nextFaceTick(m.faceEpoch.Add(time.Second)); d != time.Second {
		t.Errorf("next idle tick in %v, want 1s (the glance at 2s)", d)
	}
}

// The CLI's headers use the face at rest: ◕◕, two cells, light or dark, and
// plain eyes under NO_COLOR.
func TestStaticFace(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	for _, dark := range []bool{false, true} {
		got := staticFace(dark)
		if plain := ansi.Strip(got); plain != "◕◕" {
			t.Errorf("dark=%v: face reads %q, want ◕◕", dark, plain)
		}
		if w := ansi.StringWidth(got); w != 2 {
			t.Errorf("dark=%v: face is %d cells, want 2", dark, w)
		}
	}
	t.Setenv("NO_COLOR", "1")
	if got := ansi.Strip(staticFace(true)); got != "◕◕" {
		t.Errorf("NO_COLOR face reads %q, want ◕◕", got)
	}
}
