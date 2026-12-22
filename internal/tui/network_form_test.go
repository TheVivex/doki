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

func typeText(m Model, text string) Model {
	for _, r := range text {
		m = update(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

func openForm(t *testing.T, source Source) Model {
	t.Helper()
	m := networksWith(source, docker.NetworkInfo{ID: "1", Name: "aaa"}, docker.NetworkInfo{ID: "2", Name: "zajeta"})
	m = typeText(m, "n")
	if m.form == nil {
		t.Fatal("n nie otwiera formularza")
	}
	return m
}

func TestNetworkFormCreates(t *testing.T) {
	var calls []string
	m := openForm(t, fakeSource{calls: &calls})
	// Litery będące skrótami (q, d, s) muszą trafić do pola.
	m = typeText(m, "dqs")
	m = update(update(m, keyTab), tea.PasteMsg{Content: "10.5.0.0/24"})
	m = update(update(m, keyTab), keyLeft)
	next, cmd := m.Update(keyEnter)
	if cmd == nil {
		t.Fatalf("formularz nie wysłany: %v", m.form.err)
	}
	m = next.(Model)
	if _, again := m.Update(keyEnter); again != nil {
		t.Error("drugi enter wysyła formularz ponownie")
	}
	next, cmd = m.Update(cmd())
	m = next.(Model)
	if want := []string{"network create dqs 10.5.0.0/24 true"}; !slices.Equal(calls, want) {
		t.Errorf("wywołania %v, oczekiwano %v", calls, want)
	}
	if m.form != nil || cmd == nil {
		t.Error("po utworzeniu formularz ma się zamknąć, a lista odświeżyć")
	}
	m = update(m, networksMsg{networks: []docker.NetworkInfo{{ID: "1", Name: "aaa"}, {ID: "nowa", Name: "dqs"}, {ID: "2", Name: "zajeta"}}})
	if n, _ := m.networks.selected(); n.ID != "nowa" {
		t.Errorf("zaznaczona jest sieć %q", n.Name)
	}
}

func TestNetworkFormValidation(t *testing.T) {
	for _, tt := range []struct{ name, subnet, want string }{
		{"", "", "Podaj nazwę"},
		{"zła nazwa", "", "polskich znaków"},
		{"zajeta", "", "już istnieje"},
		{"ok", "10.0.0.0", "adres/maska"},
		{"ok", "10.5.0.7/24", "10.5.0.0/24"},
	} {
		m := typeText(openForm(t, fakeSource{}), tt.name)
		m = typeText(update(m, keyTab), tt.subnet)
		next, cmd := m.Update(keyEnter)
		m = next.(Model)
		if cmd != nil || m.form.err == nil || !strings.Contains(m.form.err.Error(), tt.want) {
			t.Errorf("%q %q: błąd %v, oczekiwano %q", tt.name, tt.subnet, m.form.err, tt.want)
		}
		if w, h := lipgloss.Size(m.View().Content); w != 80 || h != 24 {
			t.Errorf("rozmiar %dx%d, oczekiwano 80x24", w, h)
		}
	}
}

func TestNetworkFormDockerError(t *testing.T) {
	m := typeText(openForm(t, fakeSource{err: errors.New("podsieć zajęta")}), "nowa")
	next, cmd := m.Update(keyEnter)
	result := cmd()

	m = update(next.(Model), result)
	if m.form == nil || m.form.busy || m.form.inputs[fieldName].Value() != "nowa" ||
		!strings.Contains(m.View().Content, "podsieć zajęta") {
		t.Error("po błędzie formularz ma zostać z wpisanymi danymi i komunikatem")
	}
	// Po anulowaniu błąd nie może przepaść.
	m = update(update(next.(Model), keyEsc), result)
	if m.form != nil || len(m.notices) != 1 {
		t.Error("błąd po zamknięciu formularza nie jest pokazany")
	}
}
