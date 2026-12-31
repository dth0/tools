// Package style holds the colour palette shared by the tools.
package style

import "github.com/charmbracelet/lipgloss"

// Styles is the set of text styles the tools render with.
type Styles struct {
	Accent, Faint, Bold, Yellow, Green, Red, Matched, Border lipgloss.Style
	TabActive, TabIdle                                       lipgloss.Style
}

var (
	ColorAccent = lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#A78BFA"}
	ColorFaint  = lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#7C808A"}
	ColorBorder = lipgloss.AdaptiveColor{Light: "#D1D5DB", Dark: "#3F434C"}
	ColorYellow = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FBBF24"}
	ColorGreen  = lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#4ADE80"}
	ColorRed    = lipgloss.AdaptiveColor{Light: "#B91C1C", Dark: "#F87171"}
)

// New returns styles adapted to the terminal's light or dark background.
func New(r *lipgloss.Renderer) Styles {
	return Styles{
		Accent:    r.NewStyle().Foreground(ColorAccent),
		Faint:     r.NewStyle().Foreground(ColorFaint),
		Bold:      r.NewStyle().Bold(true),
		Yellow:    r.NewStyle().Foreground(ColorYellow),
		Green:     r.NewStyle().Foreground(ColorGreen),
		Red:       r.NewStyle().Foreground(ColorRed),
		Matched:   r.NewStyle().Foreground(ColorAccent).Bold(true).Underline(true),
		Border:    r.NewStyle().Foreground(ColorBorder),
		TabActive: r.NewStyle().Foreground(ColorAccent).Bold(true),
		TabIdle:   r.NewStyle().Foreground(ColorFaint),
	}
}

// NewANSI uses the terminal's own 16-colour palette, which never needs
// a background-colour query.
func NewANSI(r *lipgloss.Renderer) Styles {
	type c = lipgloss.Color
	return Styles{
		Accent:    r.NewStyle().Foreground(c("5")),
		Faint:     r.NewStyle().Faint(true),
		Bold:      r.NewStyle().Bold(true),
		Yellow:    r.NewStyle().Foreground(c("3")),
		Green:     r.NewStyle().Foreground(c("2")),
		Red:       r.NewStyle().Foreground(c("1")),
		Matched:   r.NewStyle().Foreground(c("5")).Bold(true).Underline(true),
		Border:    r.NewStyle().Faint(true),
		TabActive: r.NewStyle().Foreground(c("5")).Bold(true),
		TabIdle:   r.NewStyle().Faint(true),
	}
}
