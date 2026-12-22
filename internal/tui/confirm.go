package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const confirmMaxWidth = 60

// confirmDialog to pytanie wyświetlane nad listą przed wykonaniem operacji.
type confirmDialog struct {
	question string
	yes      bool // zaznaczony jest przycisk „Tak”; na początku „Nie”
	accept   func(*Model) tea.Cmd
	keys     confirmKeyMap
}

// handleConfirmKey obsługuje klawisze, gdy pytanie jest otwarte. Pozostałe
// skróty są wtedy wyłączone.
func (m *Model) handleConfirmKey(msg tea.KeyPressMsg) tea.Cmd {
	dialog := m.confirm
	switch {
	case key.Matches(msg, dialog.keys.Quit):
		return tea.Quit
	case key.Matches(msg, dialog.keys.Left):
		dialog.yes = true
	case key.Matches(msg, dialog.keys.Right):
		dialog.yes = false
	case key.Matches(msg, dialog.keys.Choose):
		m.closeConfirm()
		if dialog.yes {
			return dialog.accept(m)
		}
	case key.Matches(msg, dialog.keys.Cancel):
		m.closeConfirm()
	}
	return nil
}

func (m *Model) closeConfirm() {
	m.confirm = nil
	m.layout()
}

func (d *confirmDialog) box(width, _ int) string {
	yes, no := buttonStyle, selectedButtonStyle
	if d.yes {
		yes, no = no, yes
	}
	buttons := lipgloss.JoinHorizontal(lipgloss.Top, yes.Render("Tak"), "  ", no.Render("Nie"))
	return dialogStyle.
		Width(min(confirmMaxWidth, width)).
		Render(d.question + "\n\n" + buttons)
}
