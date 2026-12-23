package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"doki/internal/docker"
)

var (
	keyTab  = tea.KeyPressMsg{Code: tea.KeyTab}
	keyDown = tea.KeyPressMsg{Code: tea.KeyDown}
	keyEsc  = tea.KeyPressMsg{Code: tea.KeyEscape}
)

// openImages przechodzi do obrazów przez menu i wczytuje listę.
func openImages(t *testing.T) Model {
	t.Helper()
	m := listWith(fakeSource{}, docker.Container{ID: "x", Name: "web", Active: true})
	next, cmd := update(update(m, keyTab), keyDown).Update(keyEnter)
	if cmd == nil {
		t.Fatal("wybór widoku nie pobiera listy")
	}
	return update(next.(Model), cmd())
}

func TestMenuSwitchesSection(t *testing.T) {
	m := openImages(t)
	v := m.View().Content
	for _, want := range []string{"obrazy: 1", "nginx", "latest", "tak (2)", "225 MB"} {
		if !strings.Contains(v, want) {
			t.Errorf("brak %q", want)
		}
	}
	if strings.Contains(v, "web") {
		t.Error("nadal widać kontenery")
	}

	// Menu zapamiętuje bieżący widok, a za ostatnią pozycją wraca do pierwszej.
	m = update(m, keyTab)
	if m.menu.cursor != int(sectionImages) {
		t.Errorf("menu otwarte na pozycji %d", m.menu.cursor)
	}
	for m.menu.cursor != int(sectionContainers) {
		m = update(m, keyTab)
	}
	m = update(m, keyEnter)
	if v := m.View().Content; m.section != sectionContainers || !strings.Contains(v, "web") {
		t.Error("menu nie wraca do kontenerów")
	}
}

func TestMenuCancel(t *testing.T) {
	m := listWith(fakeSource{}, docker.Container{ID: "x"})
	m = update(update(update(m, keyTab), keyDown), keyEsc)
	if m.menu != nil || m.section != sectionContainers {
		t.Error("esc nie anuluje wyboru")
	}
}

func openCompose(t *testing.T) Model {
	t.Helper()
	m := listWith(fakeSource{}, docker.Container{ID: "x", Name: "web"})
	next, cmd := update(update(update(m, keyTab), keyDown), keyDown).Update(keyEnter)
	return update(next.(Model), cmd())
}

func TestComposeList(t *testing.T) {
	v := openCompose(t).View().Content
	for _, want := range []string{"projekty Compose: 1", "sklep", "częściowo (2/3)", "db, web", "/srv/compose.yml"} {
		if !strings.Contains(v, want) {
			t.Errorf("brak %q w:\n%s", want, v)
		}
	}
}

func TestShortenHome(t *testing.T) {
	t.Setenv("HOME", "/home/ala")
	if got := shortenHome("/home/ala/a.yml,/home/alan/b.yml"); got != "~/a.yml, /home/alan/b.yml" {
		t.Errorf("otrzymano %q", got)
	}
}

// Skróty kontenerów nie mogą działać na niewidocznej liście.
func TestOtherListsIgnoreContainerKeys(t *testing.T) {
	other := []tea.KeyPressMsg{{Code: 'i', Text: "i"}}
	for name, m := range map[string]Model{"obrazy": openImages(t), "compose": openCompose(t), "sieci": networksWith(fakeSource{}, docker.NetworkInfo{Name: "n"}), "wolumeny": volumesWith(fakeSource{}, docker.Volume{Name: "v"})} {
		keys := other
		if name != "compose" {
			keys = append(keys, keyS, keyR, tea.KeyPressMsg{Code: 'l', Text: "l"})
		}
		if name == "obrazy" {
			keys = append(keys, keyEnter)
		}
		for _, k := range keys {
			next, cmd := m.Update(k)
			if got := next.(Model); cmd != nil || got.view != nil || got.confirm != nil || len(got.notices) > 0 {
				t.Errorf("%s: działa %s", name, k)
			}
		}
	}
}

func TestMenuFitsWindow(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {20, 8}, {5, 3}} {
		m := update(New(fakeSource{}), tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m = update(m, keyTab)
		if w, h := lipgloss.Size(m.View().Content); w > size[0] || h != size[1] {
			t.Errorf("rozmiar %dx%d w oknie %dx%d", w, h, size[0], size[1])
		}
	}
}

func TestFormatSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 13007054: "13 MB", 224879870: "225 MB", 999_900_000: "1 GB", 1_250_000_000: "1.25 GB"} {
		if got := formatSize(n); got != want {
			t.Errorf("%d: %q, oczekiwano %q", n, got, want)
		}
	}
}

// Samo d niczego nie usuwa, usuwanie jest pod ctrl+d.
func TestPlainDDoesNotDelete(t *testing.T) {
	d := tea.KeyPressMsg{Code: 'd', Text: "d"}
	for name, m := range map[string]Model{
		"kontenery": listWith(fakeSource{}, docker.Container{ID: "x", Name: "web"}),
		"obrazy":    openImages(t),
		"sieci":     networksWith(fakeSource{}, docker.NetworkInfo{Name: "n"}),
		"wolumeny":  volumesWith(fakeSource{}, docker.Volume{Name: "v"}),
	} {
		if got := update(m, d); got.confirm != nil || len(got.notices) > 0 {
			t.Errorf("%s: działa d", name)
		}
		if got := update(m, keyCtrlD); got.confirm == nil && len(got.notices) == 0 {
			t.Errorf("%s: nie działa ctrl+d", name)
		}
	}
}
