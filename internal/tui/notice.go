package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const noticeMaxWidth = 70

// notice to wiadomość w okienku z przyciskiem OK.
type notice struct {
	text  string
	error bool
}

// showError pokazuje okienko z błędem. Kolejne wiadomości czekają, aż użytkownik
// zamknie poprzednie, żeby żadna nie przepadła.
func (m *Model) showError(text string) {
	m.notices = append(m.notices, notice{text: text, error: true})
	m.layout()
}

// showInfo pokazuje takie samo okienko, ale ze zwykłą informacją.
func (m *Model) showInfo(text string) {
	m.notices = append(m.notices, notice{text: text})
	m.layout()
}

// handleNoticeKey obsługuje klawisze, gdy okienko z wiadomością jest otwarte.
func (m *Model) handleNoticeKey(msg tea.KeyPressMsg) tea.Cmd {
	keys := newNoticeKeyMap()
	switch {
	case key.Matches(msg, keys.Quit):
		return tea.Quit
	case key.Matches(msg, keys.Close):
		m.notices = m.notices[1:]
		m.layout()
	}
	return nil
}

// box rysuje okienko z wiadomością. Za długi tekst jest ucinany tak,
// żeby przycisk zawsze był widoczny.
func (n notice) box(width, height int) string {
	title, color := "Informacja", sectionStyle
	if n.error {
		title, color = "Błąd", errorStyle.Bold(true)
	}
	style := dialogStyle.BorderForeground(color.GetForeground()).Width(min(noticeMaxWidth, width))
	inner := max(1, min(noticeMaxWidth, width)-style.GetHorizontalFrameSize())
	lines := strings.Split(ansi.Wrap(n.text, inner, "/"), "\n")
	// Poza tekstem: tytuł, przycisk i dwie puste linie.
	if room := max(1, height-style.GetVerticalFrameSize()-4); len(lines) > room {
		lines = lines[:room]
		lines[room-1] = ansi.Truncate(lines[room-1], inner-1, "") + "…"
	}
	return style.Render(color.Render(title) + "\n\n" +
		strings.Join(lines, "\n") + "\n\n" + selectedButtonStyle.Render("OK"))
}
