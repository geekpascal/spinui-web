package tui

import "github.com/charmbracelet/lipgloss"

// One accent (violet) carries identity; green/amber/red carry state only.
// AdaptiveColor picks the light or dark variant from the terminal background.
var (
	cAccent  = lipgloss.AdaptiveColor{Light: "#5B4BDB", Dark: "#A99BFF"}
	cAccent2 = lipgloss.AdaptiveColor{Light: "#7C6CF0", Dark: "#7F6DF2"}
	cText    = lipgloss.AdaptiveColor{Light: "#1F2330", Dark: "#E6E7EE"}
	cMuted   = lipgloss.AdaptiveColor{Light: "#6B6F7B", Dark: "#8B8FA3"}
	cFaint   = lipgloss.AdaptiveColor{Light: "#A3A7B3", Dark: "#4E5263"}
	cBorder  = lipgloss.AdaptiveColor{Light: "#D5D7E0", Dark: "#2E3140"}
	cOK      = lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#5FD38D"}
	cWarn    = lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#F2C14E"}
	cErr     = lipgloss.AdaptiveColor{Light: "#CF222E", Dark: "#FF7B72"}
	cAdd     = lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#5FD38D"}
	cDel     = lipgloss.AdaptiveColor{Light: "#CF222E", Dark: "#FF7B72"}
	cUserBg  = lipgloss.AdaptiveColor{Light: "#F1EFFF", Dark: "#1D1A33"}
)

var (
	sBrand   = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sBold    = lipgloss.NewStyle().Foreground(cText).Bold(true)
	sText    = lipgloss.NewStyle().Foreground(cText)
	sMuted   = lipgloss.NewStyle().Foreground(cMuted)
	sFaint   = lipgloss.NewStyle().Foreground(cFaint)
	sAccent  = lipgloss.NewStyle().Foreground(cAccent)
	sOK      = lipgloss.NewStyle().Foreground(cOK)
	sWarn    = lipgloss.NewStyle().Foreground(cWarn)
	sErr     = lipgloss.NewStyle().Foreground(cErr)
	sAdd     = lipgloss.NewStyle().Foreground(cAdd)
	sDel     = lipgloss.NewStyle().Foreground(cDel)
	sItalic  = lipgloss.NewStyle().Foreground(cMuted).Italic(true)
	sDivider = lipgloss.NewStyle().Foreground(cBorder)

	// The user's turn: a violet rail on the left and a faint tint.
	sUser = lipgloss.NewStyle().
		Border(lipgloss.ThickBorder(), false, false, false, true).
		BorderForeground(cAccent).
		Background(cUserBg).
		Foreground(cText).
		PaddingLeft(1).PaddingRight(1)

	// Tool output preview under a tool line.
	sOutput = lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, false, false, true).
		BorderForeground(cBorder).
		Foreground(cMuted).
		PaddingLeft(1).
		MarginLeft(2)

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
