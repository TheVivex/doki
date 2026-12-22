package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"doki/internal/docker"
)

func TestBadge(t *testing.T) {
	list := listWith(fakeSource{}, docker.Container{ID: "1", Name: "web", Active: true})
	opened := update(list, keyEnter)
	defer opened.view.close()
	logs := update(list, tea.KeyPressMsg{Code: 'l', Text: "l"})
	defer logs.view.close()

	models := map[string]Model{"OPIS KONTENERA": opened, "LOGI": logs}
	for s, name := range sectionNames {
		models[strings.ToUpper(name)] = chooseSection(list, section(s))
	}
	for want, m := range models {
		for _, width := range []int{80, 120, 10} {
			m := update(m, tea.WindowSizeMsg{Width: width, Height: 24})
			screen := m.View().Content
			if w, h := lipgloss.Size(screen); w != width || h != 24 {
				t.Errorf("%s: rozmiar %dx%d, oczekiwano %dx24", want, w, h, width)
			}
			lines := strings.Split(ansi.Strip(screen), "\n")
			if border := lines[len(lines)-2]; width > 20 && !strings.HasSuffix(border, "─ "+want+" ╯") {
				t.Errorf("brak plakietki %s w %q", want, border)
			}
		}
	}
}
