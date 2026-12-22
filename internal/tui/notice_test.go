package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"doki/internal/docker"
)

// Dwa błędy pokazują się po kolei, a pytanie otwarte pod nimi zostaje.
func TestErrorsQueue(t *testing.T) {
	m := update(listWith(fakeSource{}, docker.Container{ID: "x", Name: "web"}), keyS)
	m = update(m, actionMsg{id: "a", err: errors.New("pierwszy")})
	m = update(m, actionMsg{id: "b", err: errors.New("drugi")})
	for _, want := range []string{"pierwszy", "drugi", "Uruchomić kontener web?"} {
		if !strings.Contains(m.View().Content, want) {
			t.Errorf("nie widać %q", want)
		}
		if want != "Uruchomić kontener web?" {
			m = update(m, keyEnter)
		}
	}
	if len(m.actions) != 0 {
		t.Error("enter zamykający błąd uruchomił operację")
	}
}

func TestErrorFitsWindow(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {30, 12}, {10, 4}} {
		m := update(New(fakeSource{}), tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m.showError(strings.Repeat("/bardzo/długa/ścieżka", 100))
		if w, h := lipgloss.Size(m.View().Content); w > size[0] || h != size[1] {
			t.Errorf("rozmiar %dx%d w oknie %dx%d", w, h, size[0], size[1])
		}
	}
}
