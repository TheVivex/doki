package tui

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

// view to ekran jednego kontenera, otwierany zamiast listy.
type view interface {
	setSize(width, height int)
	handleKey(msg tea.KeyPressMsg) tea.Cmd
	helpKeys() help.KeyMap
	title() string
	name() string // nazwa widoku na plakietce w rogu
	content(width int) string
	// close przerywa pobieranie danych dla widoku.
	close()
}

// openView pokazuje widok w miejscu listy.
func (m *Model) openView(v view) {
	m.view = v
	m.layout()
}

func (m *Model) closeView() {
	m.view.close()
	m.view = nil
	m.layout()
}

func newViewport(scroll table.KeyMap) viewport.Model {
	vp := viewport.New()
	vp.KeyMap = viewport.KeyMap{
		Up:       scroll.LineUp,
		Down:     scroll.LineDown,
		PageUp:   scroll.PageUp,
		PageDown: scroll.PageDown,
	}
	return vp
}

// scrollViewport obsługuje klawisze przewijania.
func scrollViewport(vp *viewport.Model, scroll table.KeyMap, msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, scroll.GotoTop):
		vp.GotoTop()
	case key.Matches(msg, scroll.GotoBottom):
		vp.GotoBottom()
	default:
		var cmd tea.Cmd
		*vp, cmd = vp.Update(msg)
		return cmd
	}
	return nil
}
