package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"doki/internal/docker"
)

func TestConfirmCancel(t *testing.T) {
	m := listWith(fakeSource{}, docker.Container{ID: "x", Name: "web", Active: true})
	esc := tea.KeyPressMsg{Code: tea.KeyEscape}
	for _, keys := range [][]tea.KeyPressMsg{
		{keyEnter}, // na początku zaznaczone jest „Nie”
		{keyLeft, keyRight, keyEnter},
		{keyLeft, esc},
	} {
		open := update(m, keyS)
		if !strings.Contains(open.View().Content, "Zatrzymać kontener web?") {
			t.Fatal("nie widać pytania")
		}
		for _, k := range keys[:len(keys)-1] {
			open = update(open, k)
		}
		next, cmd := open.Update(keys[len(keys)-1])
		if closed := next.(Model); cmd != nil || closed.confirm != nil || len(closed.actions) != 0 {
			t.Errorf("%v nie anuluje operacji", keys)
		}
	}
}

func TestConfirmBlocksOtherKeys(t *testing.T) {
	m := update(listWith(fakeSource{}, docker.Container{ID: "x", Active: true}), keyS)
	for _, k := range []tea.KeyPressMsg{keyS, keyR, {Code: 'l', Text: "l"}, {Code: 't', Text: "t"}} {
		next, cmd := m.Update(k)
		if got := next.(Model); cmd != nil || got.confirm != m.confirm || got.view != nil {
			t.Errorf("%s działa mimo otwartego pytania", k)
		}
	}
}

// Potwierdzenie ma dotyczyć kontenera z pytania, nawet gdy zniknął z listy
// i zaznaczenie przeskoczyło na inny.
func TestConfirmKeepsContainer(t *testing.T) {
	var calls []string
	m := update(listWith(fakeSource{calls: &calls}, docker.Container{ID: "x", Active: true}), keyS)
	m = update(m, containersMsg{containers: []docker.Container{{ID: "inny", Active: true}}})
	_, cmd := update(m, keyLeft).Update(keyEnter)
	cmd()
	if !slices.Equal(calls, []string{"stop x"}) {
		t.Errorf("wywołania %v", calls)
	}
}

func TestConfirmFitsWindow(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {30, 12}, {10, 4}} {
		m := listWith(fakeSource{}, docker.Container{ID: "x", Name: strings.Repeat("n", 100)})
		m = update(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m = update(m, keyS)
		if w, h := lipgloss.Size(m.View().Content); w > size[0] || h != size[1] {
			t.Errorf("rozmiar %dx%d w oknie %dx%d", w, h, size[0], size[1])
		}
	}
}
