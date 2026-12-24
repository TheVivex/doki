package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	wheelLines = 3
	// doubleClick to czas, w którym kolejny klik jest pomijany. Bez tego
	// dwuklik otwierałby wiersz, a potem to, co pojawiło się w jego miejscu.
	doubleClick = 300 * time.Millisecond
	// listTop to wiersz ekranu z pierwszym elementem listy: nad nim są
	// nagłówek aplikacji, ramka i nagłówek tabeli.
	listTop = 3
)

// popup to okienko na środku ekranu.
type popup interface {
	box(width, height int) string
	// click obsługuje klik w kolumnę col danej linii okienka.
	click(m *Model, lines []string, line, col int) tea.Cmd
}

// popup zwraca okienko, które jest na wierzchu, albo nil.
func (m *Model) popup() popup {
	switch {
	case len(m.notices) > 0:
		return m.notices[0]
	case m.confirm != nil:
		return m.confirm
	case m.menu != nil:
		return m.menu
	case m.form != nil:
		return m.form
	case m.create != nil:
		return m.create
	}
	return nil
}

var enterKey = tea.KeyPressMsg{Code: tea.KeyEnter}

// handleClick sprawia, że lewy przycisk działa jak Enter na klikniętym elemencie.
func (m Model) handleClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if msg.Button != tea.MouseLeft || time.Since(m.lastClick) < doubleClick {
		return m, nil
	}
	if p := m.popup(); p != nil {
		box := p.box(m.width, m.height)
		x, y := popupPosition(box, m.width, m.height)
		lines := strings.Split(ansi.Strip(box), "\n")
		line, col := msg.Y-y, msg.X-x
		if line < 0 || line >= len(lines) || col < 0 || col >= lipgloss.Width(box) {
			return m, nil
		}
		m.lastClick = time.Now()
		return m, p.click(&m, lines, line, col)
	}
	if m.view != nil || msg.X < 1 || msg.X >= m.width-1 || !m.currentList().selectRow(msg.Y-listTop) {
		return m, nil
	}
	m.lastClick = time.Now()
	return m.Update(enterKey)
}

// handleWheel przewija widok albo listę tak jak strzałki.
func (m *Model) handleWheel(msg tea.MouseWheelMsg) tea.Cmd {
	arrow := tea.KeyPressMsg{Code: tea.KeyDown}
	switch msg.Button {
	case tea.MouseWheelDown:
	case tea.MouseWheelUp:
		arrow.Code = tea.KeyUp
	default:
		return nil
	}
	if p := m.popup(); p != nil {
		if p == popup(m.menu) {
			return m.handleMenuKey(arrow)
		}
		return nil
	}
	for range wheelLines {
		if m.view != nil {
			m.view.handleKey(arrow)
		} else {
			m.currentList().handleKey(arrow)
		}
	}
	return nil
}

// buttonHit mówi, czy kolumna col leży na przycisku z danym napisem.
func buttonHit(line string, col int, label string) bool {
	i := strings.LastIndex(line, label)
	if i < 0 {
		return false
	}
	start := lipgloss.Width(line[:i]) - buttonStyle.GetPaddingLeft()
	end := start + lipgloss.Width(label) + buttonStyle.GetHorizontalPadding()
	return col >= start && col < end
}

// buttonsLine to numer linii z przyciskami: ostatniej przed marginesem i ramką.
func buttonsLine(lines []string) int { return len(lines) - 3 }

func (n notice) click(m *Model, lines []string, line, col int) tea.Cmd {
	if line == buttonsLine(lines) && buttonHit(lines[line], col, "OK") {
		return m.handleNoticeKey(enterKey)
	}
	return nil
}

func (d *confirmDialog) click(m *Model, lines []string, line, col int) tea.Cmd {
	if line != buttonsLine(lines) {
		return nil
	}
	yes := buttonHit(lines[line], col, "Tak")
	if !yes && !buttonHit(lines[line], col, "Nie") {
		return nil
	}
	d.yes = yes
	return m.handleConfirmKey(enterKey)
}

func (s *sectionMenu) click(m *Model, _ []string, line, _ int) tea.Cmd {
	i := line - popupTop - menuHeader
	if i < 0 || i >= len(sectionNames) {
		return nil
	}
	s.cursor = i
	return m.handleMenuKey(enterKey)
}

func (f *networkForm) click(m *Model, lines []string, line, col int) tea.Cmd {
	if f.busy {
		return nil
	}
	switch line - popupTop {
	case formNameLine:
		f.setFocus(fieldName)
	case formSubnetLine:
		f.setFocus(fieldSubnet)
	case formInternalLine:
		f.setFocus(fieldInternal)
		if buttonHit(lines[line], col, "Tak") {
			f.internal = false
		} else if buttonHit(lines[line], col, "Nie") {
			f.internal = true
		}
	case formSubmitLine:
		if buttonHit(lines[line], col, "Utwórz") {
			return m.handleFormKey(enterKey)
		}
	}
	return nil
}
