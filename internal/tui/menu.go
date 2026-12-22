package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	menuWidth  = 30
	menuHeader = 2 // linie nad pierwszą pozycją: tytuł i odstęp
	popupTop   = 2 // ramka i margines nad treścią okienka
)

// sectionMenu to okienko z wyborem listy.
type sectionMenu struct {
	cursor int
	keys   menuKeyMap
}

func (m *Model) openMenu() {
	current := m.section
	if m.project != "" {
		current = sectionCompose // kontenery projektu są częścią widoku Compose
	}
	m.menu = &sectionMenu{cursor: int(current), keys: newMenuKeyMap()}
	m.layout()
}

// handleMenuKey obsługuje klawisze, gdy menu jest otwarte.
func (m *Model) handleMenuKey(msg tea.KeyPressMsg) tea.Cmd {
	menu, n := m.menu, len(sectionNames)
	switch {
	case key.Matches(msg, menu.keys.Quit):
		return tea.Quit
	case key.Matches(msg, menu.keys.Next):
		menu.cursor = (menu.cursor + 1) % n
	case key.Matches(msg, menu.keys.Prev):
		menu.cursor = (menu.cursor + n - 1) % n
	case key.Matches(msg, menu.keys.Choose):
		m.menu = nil
		return m.showSection(section(menu.cursor))
	case key.Matches(msg, menu.keys.Cancel):
		m.menu = nil
		m.layout()
	}
	return nil
}

func (s *sectionMenu) box(width, _ int) string {
	style := dialogStyle.Align(lipgloss.Left).Width(min(menuWidth, width))
	inner := max(1, min(menuWidth, width)-style.GetHorizontalFrameSize())
	lines := []string{sectionStyle.Render("Wybierz widok"), ""}
	for i, name := range sectionNames {
		item := lipgloss.NewStyle().Padding(0, 1).Width(inner)
		if i == s.cursor {
			item = item.Inherit(tableStyles().Selected)
		}
		lines = append(lines, item.Render(name))
	}
	return style.Render(strings.Join(lines, "\n"))
}

// placeOver rysuje okienko na środku gotowego ekranu.
func placeOver(screen, box string, width, height int) string {
	x, y := popupPosition(box, width, height)
	return lipgloss.NewCanvas(width, height).
		Compose(lipgloss.NewCompositor(
			lipgloss.NewLayer(screen),
			lipgloss.NewLayer(box).X(x).Y(y).Z(1),
		)).
		Render()
}

func popupPosition(box string, width, height int) (x, y int) {
	return max(0, (width-lipgloss.Width(box))/2), max(0, (height-lipgloss.Height(box))/2)
}
