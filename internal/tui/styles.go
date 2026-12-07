package tui

import "github.com/charmbracelet/lipgloss"

// Standard accessible semantic palette with light and dark adaptive variants.
var (
	cAccent  = lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#A78BFA"}
	cAccent2 = lipgloss.AdaptiveColor{Light: "#7C3AED", Dark: "#8B5CF6"}
	cInfo    = lipgloss.AdaptiveColor{Light: "#0969DA", Dark: "#58A6FF"}
	cText    = lipgloss.AdaptiveColor{Light: "#1F2330", Dark: "#E6EDF3"}
	cMuted   = lipgloss.AdaptiveColor{Light: "#57606A", Dark: "#8B949E"}
	cFaint   = lipgloss.AdaptiveColor{Light: "#8C959F", Dark: "#545D68"}
	cBorder  = lipgloss.AdaptiveColor{Light: "#D0D7DE", Dark: "#30363D"}
	cOK      = lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#3FB950"}
	cWarn    = lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#E3B341"}
	cErr     = lipgloss.AdaptiveColor{Light: "#CF222E", Dark: "#F85149"}
	cAdd     = lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#3FB950"}
	cDel     = lipgloss.AdaptiveColor{Light: "#CF222E", Dark: "#F85149"}
	cAddBg   = lipgloss.AdaptiveColor{Light: "#DAFBE1", Dark: "#12261E"}
	cDelBg   = lipgloss.AdaptiveColor{Light: "#FFEBE9", Dark: "#2A1517"}
	cUserBg  = lipgloss.AdaptiveColor{Light: "#F1EFFF", Dark: "#1D1A33"}
)

var (
	sBrand   = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sBold    = lipgloss.NewStyle().Foreground(cText).Bold(true)
	sText    = lipgloss.NewStyle().Foreground(cText)
	sMuted   = lipgloss.NewStyle().Foreground(cMuted)
	sFaint   = lipgloss.NewStyle().Foreground(cFaint)
	sAccent  = lipgloss.NewStyle().Foreground(cAccent)
	sThought = lipgloss.NewStyle().Foreground(cAccent).Faint(true)
	sInfo    = lipgloss.NewStyle().Foreground(cInfo)
	sLink    = lipgloss.NewStyle().Foreground(cInfo).Underline(true)
	sOK      = lipgloss.NewStyle().Foreground(cOK)
	sWarn    = lipgloss.NewStyle().Foreground(cWarn)
	sErr     = lipgloss.NewStyle().Foreground(cErr)
	sAdd     = lipgloss.NewStyle().Foreground(cAdd)
	sDel     = lipgloss.NewStyle().Foreground(cDel)
	sAddLine = lipgloss.NewStyle().Foreground(cAdd).Background(cAddBg)
	sDelLine = lipgloss.NewStyle().Foreground(cDel).Background(cDelBg)
	sItalic  = lipgloss.NewStyle().Foreground(cMuted).Italic(true)
	sDivider = lipgloss.NewStyle().Foreground(cBorder)

	// File-change status badges (A = added, M = modified, D = deleted).
	sBadgeAdd = lipgloss.NewStyle().Foreground(cAdd).Bold(true)
	sBadgeMod = lipgloss.NewStyle().Foreground(cWarn).Bold(true)
	sBadgeDel = lipgloss.NewStyle().Foreground(cDel).Bold(true)

	// The user's turn: the chat box's violet ❯ before it and a faint tint
	// (drawUser).
	sUserMark = lipgloss.NewStyle().Foreground(cAccent).Background(cUserBg).Bold(true)
	sUser     = lipgloss.NewStyle().
			Background(cUserBg).
			Foreground(cText).
			PaddingRight(1)

	// Tool output / inline diff preview under a tool line.
	sOutput = lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, false, false, true).
		BorderForeground(cBorder).
		Foreground(cMuted).
		PaddingLeft(1).
		MarginLeft(2)

	// Compact files-changed summary box shown at the end of a turn.
	sFilesBox = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, false, false, true).
			BorderForeground(cAccent2).
			PaddingLeft(1).
			MarginLeft(0)

	sPanel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cWarn).
		Padding(0, 1)

	sPlanBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(cAccent2).
			Padding(0, 1)

	sKey     = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sKeyHint = lipgloss.NewStyle().Foreground(cMuted)
)
