package tui

import (
	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
)

var (
	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("230")).
			Background(lipgloss.Color("62")).
			Padding(0, 1)

	// badgeStyle to plakietka z nazwą widoku.
	badgeStyle = lipgloss.NewStyle().
			Bold(true).
			Padding(0, 1).
			Foreground(lipgloss.Color("16")).
			Background(lipgloss.Color("214"))

	bodyStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("62")).
			Padding(0, 1)

	footerStyle = lipgloss.NewStyle().Padding(0, 1)
)

var (
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	logTimeStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
)

// logNameColors rozróżniają kontenery w logach projektu.
var logNameColors = []string{"214", "78", "75", "176", "221", "80", "209", "147"}

func tableStyles() table.Styles {
	s := table.DefaultStyles()
	s.Header = s.Header.Foreground(lipgloss.Color("62"))
	s.Selected = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("230")).
		Background(lipgloss.Color("62"))
	return s
}

var (
	dialogStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("214")).
			Padding(1, 2).
			Align(lipgloss.Center)

	buttonStyle = lipgloss.NewStyle().
			Padding(0, 2).
			Foreground(lipgloss.Color("252")).
			Background(lipgloss.Color("238"))

	selectedButtonStyle = buttonStyle.
				Bold(true).
				Foreground(lipgloss.Color("16")).
				Background(lipgloss.Color("214"))
)

var (
	sectionStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75"))
	labelStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	usageStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("78"))
)
