package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"doki/internal/docker"
)

func TestContainerUsage(t *testing.T) {
	msg := containersMsg{containers: []docker.Container{{ID: "1", Name: "web", Active: true}, {ID: "2", Name: "stary"}}}
	next, cmd := New(fakeSource{}).Update(msg)
	if cmd == nil {
		t.Fatal("lista nie uruchamia pomiaru")
	}
	m := update(next.(Model), tea.WindowSizeMsg{Width: 80, Height: 24})
	if _, again := m.Update(msg); again != nil {
		t.Error("drugi pomiar rusza przed końcem pierwszego")
	}

	// Zatrzymany kontener nie pokazuje zużycia, nawet gdy pomiar go obejmował.
	m = update(m, usageMsg{"1": {CPU: 1, Memory: 0.123}, "2": {CPU: 0.077}})
	for _, width := range []int{80, 120} {
		s := update(m, tea.WindowSizeMsg{Width: width, Height: 24}).View().Content
		for _, want := range []string{"CPU", "PAMIĘĆ", "100.0%", "12.3%"} {
			if !strings.Contains(s, want) {
				t.Errorf("szerokość %d: brak %q w:\n%s", width, want, s)
			}
		}
		if strings.Contains(s, "7.7%") {
			t.Error("zatrzymany kontener pokazuje zużycie")
		}
		if w, h := lipgloss.Size(s); w != width || h != 24 {
			t.Errorf("rozmiar %dx%d, oczekiwano %dx24", w, h, width)
		}
	}
	if _, cmd := m.Update(msg); cmd == nil {
		t.Error("po zakończonym pomiarze nie rusza następny")
	}
	opened := update(m, keyEnter)
	defer opened.view.close()
	if _, cmd := opened.Update(msg); cmd != nil {
		t.Error("lista mierzy zużycie, gdy zasłania ją opis")
	}
}
