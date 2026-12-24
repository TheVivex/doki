package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"doki/internal/docker"
)

var keyCtrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}

func openCreate(t *testing.T, source Source) Model {
	t.Helper()
	m := imagesWith(source, docker.Image{ID: "i1", Repository: "nginx", Tag: "1"})
	next, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	m = next.(Model)
	if m.create == nil || cmd == nil {
		t.Fatal("c nie otwiera formularza albo nie pobiera sieci")
	}
	return update(m, networksMsg{networks: []docker.NetworkInfo{{ID: "1", Name: "bridge"}, {ID: "2", Name: "siec"}}})
}

func TestContainerFormCreates(t *testing.T) {
	var calls []string
	m := openCreate(t, fakeSource{calls: &calls})
	m = update(typeText(m, "dqs"), keyTab)
	m = update(m, tea.PasteMsg{Content: "# komentarz\nA=1\n\nB=x y=z"})
	m = typeText(update(m, keyEnter), "C=") // enter w tym polu to nowa linia
	m = update(update(m, keyTab), keyRight)
	next, cmd := m.Update(keyEnter)
	if cmd == nil {
		t.Fatalf("formularz nie wysłany: %v", m.create.err)
	}
	m = next.(Model)
	if _, again := m.Update(keyEnter); again != nil {
		t.Error("drugi enter wysyła formularz ponownie")
	}
	m = update(m, containersMsg{}) // kończy zapytanie z Init
	next, cmd = m.Update(cmd())
	m = next.(Model)
	if want := []string{"create nginx:1 dqs [A=1 B=x y=z C=] siec"}; !slices.Equal(calls, want) {
		t.Errorf("wywołania %q, oczekiwano %q", calls, want)
	}
	if m.create != nil || m.section != sectionContainers || cmd == nil {
		t.Error("po utworzeniu ma być widać odświeżaną listę kontenerów")
	}
	m = update(m, containersMsg{containers: []docker.Container{{ID: "a"}, {ID: "nowy"}, {ID: "z"}}})
	if c, _ := m.containers.selected(); c.ID != "nowy" {
		t.Errorf("zaznaczony jest kontener %q", c.ID)
	}
}

func TestContainerFormValidation(t *testing.T) {
	for _, tt := range []struct{ name, env, want string }{
		{"zła nazwa", "", "polskich znaków"},
		{"x", "", "2 znaki"},
		{"ok", "A=1\nB", "linii 2"},
		{"ok", "=1", "linii 1"},
		{"ok", "A B=1", "linii 1"},
	} {
		m := update(typeText(openCreate(t, fakeSource{}), tt.name), keyTab)
		m = update(update(m, tea.PasteMsg{Content: tt.env}), keyTab)
		next, cmd := m.Update(keyEnter)
		m = next.(Model)
		if cmd != nil || m.create.err == nil || !strings.Contains(m.create.err.Error(), tt.want) {
			t.Errorf("%q %q: błąd %v, oczekiwano %q", tt.name, tt.env, m.create.err, tt.want)
		}
		if w, h := lipgloss.Size(m.View().Content); w != 80 || h != 24 {
			t.Errorf("rozmiar %dx%d, oczekiwano 80x24", w, h)
		}
	}
}

func TestContainerFormDockerError(t *testing.T) {
	m := typeText(openCreate(t, fakeSource{err: errors.New("nazwa zajęta")}), "web")
	next, cmd := m.Update(keyEnter)
	result := cmd()

	m = update(next.(Model), result)
	if m.create == nil || m.create.busy || m.create.name.Value() != "web" || !strings.Contains(m.View().Content, "nazwa zajęta") {
		t.Error("po błędzie formularz ma zostać z wpisanymi danymi i komunikatem")
	}
	// Po anulowaniu błąd nie może przepaść.
	m = openCreate(t, fakeSource{err: errors.New("nazwa zajęta")})
	next, cmd = m.Update(keyEnter)
	m = update(update(next.(Model), keyEsc), cmd())
	if m.create != nil || len(m.notices) != 1 {
		t.Error("błąd po zamknięciu formularza nie jest pokazany")
	}
}

func TestContainerFormKeys(t *testing.T) {
	m := openCreate(t, fakeSource{})
	// Ctrl+C kończy program i na liście obrazów, i w formularzu.
	for name, m := range map[string]Model{"formularz": m, "obrazy": imagesWith(fakeSource{})} {
		_, cmd := m.Update(keyCtrlC)
		if cmd == nil {
			t.Fatalf("%s: ctrl+c nie zamyka aplikacji", name)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s: ctrl+c nie zamyka aplikacji", name)
		}
	}
	// Strzałki przechodzą między polami, a w zmiennych najpierw po liniach.
	up := tea.KeyPressMsg{Code: tea.KeyUp}
	m = update(update(m, keyDown), tea.PasteMsg{Content: "A=1\nB=2"})
	if m = update(m, up); m.create.focus != containerFieldEnv {
		t.Error("strzałka wyszła z pola zmiennych przed pierwszą linią")
	}
	if m = update(m, up); m.create.focus != containerFieldName {
		t.Error("strzałka w górę nie wychodzi z pierwszej linii")
	}
	if m = update(update(update(m, keyDown), keyDown), keyDown); m.create.focus != containerFieldNetwork {
		t.Error("strzałka w dół nie wychodzi z ostatniej linii")
	}
	if m = update(update(m, keyRight), keyRight); m.create.network != "bridge" {
		t.Errorf("wybór sieci się nie zapętla: %s", m.create.network)
	}
}

func TestContainerFormMouse(t *testing.T) {
	m := openCreate(t, fakeSource{})
	m, _ = clickOn(t, m, "Zmienne")
	if m.create.focus != containerFieldEnv {
		t.Error("klik nie aktywuje pola zmiennych")
	}
	m, _ = clickOn(t, m, "›  ") // koniec wyboru sieci
	if m.create.network != "siec" {
		t.Errorf("klik wybrał sieć %q", m.create.network)
	}
	if _, cmd := clickOn(t, m, "Utwórz i uruchom"); cmd == nil {
		t.Error("klik w przycisk nie wysyła formularza")
	}
}
