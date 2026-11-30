package tui

import (
	"reflect"
	"regexp"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
)

// Shift+Enter: most terminals send the same byte for it as for Enter, so a
// program can't tell them apart unless it asks. Run asks for xterm's
// "modifyOtherKeys" level 1, which terminals such as xterm, iTerm2, Ghostty
// and WezTerm honour: a modified key without a usual encoding of its own,
// such as Shift+Enter, then arrives as ESC [ 27 ; mod ; code ~. Some
// terminals send the "CSI u" form, ESC [ code ; mod u, instead. Bubble Tea
// doesn't know either and passes them on as an unknown sequence; modifiedKey
// turns them back into keys. Elsewhere, Ctrl+J and \ then Enter still work.
const (
	enableModifiedKeys = "\x1b[>4;1m"
	resetModifiedKeys  = "\x1b[>4m"
)

// newlineMsg is a modified Enter (Shift, Ctrl or Alt): a new line in the box.
type newlineMsg struct{}

var (
	modifyOtherKeysRE = regexp.MustCompile(`^\x1b\[27;(\d+);(\d+)~$`)
	csiURE            = regexp.MustCompile(`^\x1b\[(\d+);(\d+)u$`)
)

// unknownSequence returns the bytes of Bubble Tea's message for an input
// sequence it didn't recognise (an unexported type), or nil.
func unknownSequence(msg tea.Msg) []byte {
	if msg == nil {
		return nil
	}
	t := reflect.TypeOf(msg)
	if t.Name() != "unknownCSISequenceMsg" || t.Kind() != reflect.Slice || t.Elem().Kind() != reflect.Uint8 {
		return nil
	}
	return reflect.ValueOf(msg).Bytes()
}

// modifiedKey translates a modifyOtherKeys or CSI u sequence into the key
// it stands for. ok is false for anything else.
func modifiedKey(seq []byte) (msg tea.Msg, ok bool) {
	var code, mod int
	if m := modifyOtherKeysRE.FindSubmatch(seq); m != nil {
		mod, _ = strconv.Atoi(string(m[1]))
		code, _ = strconv.Atoi(string(m[2]))
	} else if m := csiURE.FindSubmatch(seq); m != nil {
		code, _ = strconv.Atoi(string(m[1]))
		mod, _ = strconv.Atoi(string(m[2]))
	} else {
		return nil, false
	}
	shift := mod >= 2 && (mod-1)&1 != 0
	switch {
	case code == 13:
		if mod <= 1 {
			return tea.KeyMsg{Type: tea.KeyEnter}, true
		}
		return newlineMsg{}, true
	case code == 9:
		if shift {
			return tea.KeyMsg{Type: tea.KeyShiftTab}, true
		}
		return tea.KeyMsg{Type: tea.KeyTab}, true
	case code == 27:
		return tea.KeyMsg{Type: tea.KeyEsc}, true
	case code == 127 || code == 8:
		return tea.KeyMsg{Type: tea.KeyBackspace}, true
	case code == 32:
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}, true
	case code > 32 && code != 127 && code < 0x110000:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{rune(code)}}, true
	}
	return nil, false
}
