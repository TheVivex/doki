package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

var (
	keyCtrlA = tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}
	keyCtrlD = tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
)

func TestPruneImages(t *testing.T) {
	images := []docker.Image{
		{ID: "a", Repository: "app", Tag: "1", Size: 1_000_000},
		{ID: "a", Repository: "app", Tag: "2", Size: 1_000_000}, // ten sam obraz, liczony raz
		{ID: "b", Repository: "db", Tag: "1", Size: 5_000_000, Containers: 1},
		{ID: "c", Repository: "<none>", Tag: "<none>", Size: 2_000_000},
	}
	var calls []string
	m := imagesWith(fakeSource{calls: &calls}, images...)
	if _, cmd := m.Update(keyCtrlA); cmd == nil {
		t.Fatal("ctrl+a nie sprawdza obrazów")
	}
	m = update(m, pruneMsg{images: images})
	v := m.View().Content
	for _, want := range []string{"(3, do 3 MB)", "app:1", "app:2"} {
		if !strings.Contains(v, want) {
			t.Errorf("w pytaniu brak %q", want)
		}
	}
	if strings.Contains(v, "db:1") {
		t.Error("pytanie wymienia używany obraz")
	}
	if len(calls) != 0 {
		t.Fatalf("usuwanie bez zgody: %v", calls)
	}

	next, cmd := update(m, keyLeft).Update(keyEnter)
	if !strings.Contains(next.(Model).View().Content, "usuwanie nieużywanych obrazów") {
		t.Error("nie widać trwającego usuwania")
	}
	done := cmd()
	if want := []string{"rmi app:1", "rmi app:2", "rmi sha256:c"}; !slices.Equal(calls, want) {
		t.Errorf("wywołania %v, oczekiwano %v", calls, want)
	}
	if v := update(next.(Model), done).View().Content; !strings.Contains(v, "Usunięto nieużywane obrazy (3)") || strings.Contains(v, "Błąd") {
		t.Error("nie widać potwierdzenia usunięcia")
	}
}

func TestPruneNothingAndErrors(t *testing.T) {
	list := listWith(fakeSource{}, docker.Container{ID: "x"})
	for name, m := range map[string]Model{"kontenery": list, "compose": openCompose(t)} {
		if _, cmd := m.Update(keyCtrlA); cmd != nil {
			t.Errorf("%s: ctrl+a działa poza listą obrazów", name)
		}
	}

	m := imagesWith(fakeSource{})
	if got := update(m, pruneMsg{images: []docker.Image{{ID: "b", Containers: 1}}}); got.confirm != nil ||
		!strings.Contains(got.View().Content, "Nie ma nieużywanych obrazów") {
		t.Error("brak informacji, że nie ma czego usuwać")
	}
	if got := update(m, pruneMsg{err: errors.New("x")}); got.confirm != nil || len(got.notices) != 1 {
		t.Error("błąd pobierania listy nie jest pokazany")
	}

	// Błąd jednego obrazu nie przerywa usuwania pozostałych.
	var calls []string
	if err := removeImages(t.Context(), fakeSource{calls: &calls, err: errors.New("w użyciu")}, []string{"a", "b"}); err == nil || len(calls) != 2 {
		t.Errorf("wywołania %v, błąd %v", calls, err)
	}
}
