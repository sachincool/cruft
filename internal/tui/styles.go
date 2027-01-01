// Package tui implements the bubbletea TUI for cruft.
//
// Brand palette: stark monochrome + electric green accent for
// "freed/reclaimed" numbers. Brutalist wordmark, manifesto vibe.
package tui

import "github.com/charmbracelet/lipgloss"

var (
	// Brand colours, with darker variants for light terminal backgrounds.
	colorAccent = lipgloss.AdaptiveColor{Light: "#007A33", Dark: "#00FF66"} // electric green — "freed"
	colorWarn   = lipgloss.AdaptiveColor{Light: "#8A6100", Dark: "#FFD400"} // mustard — risky / heads-up
	colorDanger = lipgloss.AdaptiveColor{Light: "#C4160A", Dark: "#FF3B30"} // red — destructive mode active
	colorMuted  = lipgloss.AdaptiveColor{Light: "#6C6C6C", Dark: "#8A8A8A"}
	colorDim    = lipgloss.AdaptiveColor{Light: "#BBBBBB", Dark: "#444444"}
	colorFG     = lipgloss.AdaptiveColor{Light: "#000000", Dark: "#FFFFFF"}

	StyleTitle  = lipgloss.NewStyle().Foreground(colorFG).Bold(true)
	StyleAccent = lipgloss.NewStyle().Foreground(colorAccent).Bold(true)
	StyleWarn   = lipgloss.NewStyle().Foreground(colorWarn).Bold(true)
	StyleDanger = lipgloss.NewStyle().Foreground(colorDanger).Bold(true)
	StyleMuted  = lipgloss.NewStyle().Foreground(colorMuted)
	StyleDim    = lipgloss.NewStyle().Foreground(colorDim)

	StyleBanner = lipgloss.NewStyle().
			Foreground(colorFG).
			Bold(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(colorAccent).
			Padding(0, 1)

	StyleDangerBanner = lipgloss.NewStyle().
				Foreground(colorDanger).
				Bold(true).
				BorderStyle(lipgloss.DoubleBorder()).
				BorderForeground(colorDanger).
				Padding(0, 1)

	StyleFooter = lipgloss.NewStyle().
			Foreground(colorMuted).
			BorderTop(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(colorDim).
			MarginTop(1)
)

// Banner is the wordmark shown above the TUI.
//
// Modern terminal-CLI aesthetic: letterspaced caps in the brand colour,
// trailing fade ramp as the "eaten-away" metaphor. Two lines, not five
// — keeps vertical room for actual content.
const (
	BannerMark = "C R U F T"
	BannerFade = " ░▒▓"
)
