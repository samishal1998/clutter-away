// Package style holds the lipgloss palette shared by the CLI report and TUI.
package style

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/samishal1998/clutter-away/internal/model"
)

var (
	Accent  = lipgloss.AdaptiveColor{Light: "#5A4FCF", Dark: "#A79BFF"}
	Green   = lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#5FD38D"}
	Yellow  = lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#E3B341"}
	Red     = lipgloss.AdaptiveColor{Light: "#CF222E", Dark: "#FF7B72"}
	Muted   = lipgloss.AdaptiveColor{Light: "#6E7781", Dark: "#7D8590"}
	Fg      = lipgloss.AdaptiveColor{Light: "#1F2328", Dark: "#E6EDF3"}
	Surface = lipgloss.AdaptiveColor{Light: "#EEF0F3", Dark: "#262B33"}

	Bold    = lipgloss.NewStyle().Bold(true)
	Dim     = lipgloss.NewStyle().Foreground(Muted)
	Title   = lipgloss.NewStyle().Bold(true).Foreground(Accent)
	Repo    = lipgloss.NewStyle().Bold(true).Foreground(Fg)
	Remote  = lipgloss.NewStyle().Foreground(Accent)
	Size    = lipgloss.NewStyle().Bold(true)
	OK      = lipgloss.NewStyle().Foreground(Green)
	Warn    = lipgloss.NewStyle().Foreground(Yellow)
	Danger  = lipgloss.NewStyle().Foreground(Red)
	Branch  = lipgloss.NewStyle().Foreground(Accent)
	Badge   = lipgloss.NewStyle().Foreground(Muted)
	KeyHint = lipgloss.NewStyle().Foreground(Accent).Bold(true)
)

// SafetyIcon is a one-cell marker for an artifact's safety.
func SafetyIcon(s model.Safety) string {
	switch s {
	case model.Safe:
		return OK.Render("✓")
	case model.Caution:
		return Warn.Render("!")
	default:
		return Danger.Render("✗")
	}
}

func SafetyStyle(s model.Safety) lipgloss.Style {
	switch s {
	case model.Safe:
		return OK
	case model.Caution:
		return Warn
	default:
		return Danger
	}
}

// GitBadge renders a work tree's status compactly.
func GitBadge(st model.GitStatus) string {
	switch {
	case st.Err != "":
		return Danger.Render("git error")
	case st.Clean():
		s := OK.Render("✓ clean")
		if st.Ahead > 0 {
			s += Warn.Render(" ↑" + strconv.Itoa(st.Ahead) + " unpushed")
		}
		return s
	default:
		return Warn.Render("● " + st.Summary())
	}
}

// Tilde shortens a path under $HOME to ~/…
func Tilde(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}
