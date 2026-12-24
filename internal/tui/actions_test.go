package tui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"doki/internal/docker"
)

var (
	keyS     = tea.KeyPressMsg{Code: 's', Text: "s"}
	keyR     = tea.KeyPressMsg{Code: 'r', Text: "r"}
	keyCtrlR = tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}
	keyLeft  = tea.KeyPressMsg{Code: tea.KeyLeft}
	keyRight = tea.KeyPressMsg{Code: tea.KeyRight}
	keyEnter = tea.KeyPressMsg{Code: tea.KeyEnter}
)

func listWith(source Source, c docker.Container) Model {
	m := update(New(source), tea.WindowSizeMsg{Width: 80, Height: 24})
	return update(m, containersMsg{containers: []docker.Container{c}})
}

func TestActionsCallDocker(t *testing.T) {
	tests := []struct {
		key    tea.KeyPressMsg
		active bool
		want   string
	}{
		{keyS, true, "stop x"},
		{keyS, false, "start x"},
		{keyR, true, "restart x"},
	}
	for _, tt := range tests {
		var calls []string
		m := listWith(fakeSource{calls: &calls}, docker.Container{ID: "x", Active: tt.active})
		next, cmd := m.Update(tt.key)
		if cmd != nil {
			t.Fatalf("%s: operacja ruszyła bez potwierdzenia", tt.want)
		}
		next, cmd = update(next.(Model), keyLeft).Update(keyEnter)
		if cmd == nil {
			t.Fatalf("%s: brak polecenia", tt.want)
		}
		if again := update(next.(Model), tt.key); again.confirm != nil {
			t.Errorf("%s: pytanie o drugą operację w trakcie pierwszej", tt.want)
		}
		cmd()
		if !slices.Equal(calls, []string{tt.want}) {
			t.Errorf("wywołania %v, oczekiwano %q", calls, tt.want)
		}
	}
}

func imagesWith(source Source, images ...docker.Image) Model {
	m := update(New(source), tea.WindowSizeMsg{Width: 80, Height: 24})
	m = update(update(update(m, keyTab), keyDown), keyEnter)
	return update(m, imagesMsg{images: images})
}

func TestRemoveContainer(t *testing.T) {
	d := keyCtrlD
	m := update(listWith(fakeSource{}, docker.Container{ID: "x", Name: "web", Active: true}), d)
	if m.confirm != nil || !strings.Contains(m.View().Content, "Kontener web działa") {
		t.Error("działający kontener powinien dać komunikat")
	}

	var calls []string
	m = update(listWith(fakeSource{calls: &calls}, docker.Container{ID: "x", Name: "web"}), d)
	if !strings.Contains(m.View().Content, "Usunąć kontener web?") {
		t.Fatal("nie widać pytania")
	}
	_, cmd := update(m, keyLeft).Update(keyEnter)
	cmd()
	if !slices.Equal(calls, []string{"rm x"}) {
		t.Errorf("wywołania %v", calls)
	}
}

func TestResetProjectWithoutFile(t *testing.T) {
	m := update(openCompose(t), projectsMsg{projects: []docker.Project{{Name: "sklep", ConfigFiles: "/nie/ma.yml"}}})
	m = update(m, keyCtrlR)
	if m.confirm != nil || len(m.notices) != 1 || !strings.Contains(m.notices[0].text, "/nie/ma.yml") {
		t.Error("brak pliku compose powinien dać komunikat zamiast pytania")
	}
}

func TestProjectActions(t *testing.T) {
	file := filepath.Join(t.TempDir(), "compose.yml")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		key    tea.KeyPressMsg
		active int
		want   string
	}{
		{keyS, 2, "compose stop sklep"},
		{keyS, 1, "compose stop sklep"}, // częściowo działający
		{keyS, 0, "compose start sklep"},
		{keyR, 2, "compose restart sklep"},
		{keyCtrlD, 2, "compose down sklep"},
		{keyCtrlR, 2, "compose reset sklep"},
		{keyCtrlR, 0, "compose reset sklep"},
	}
	for _, tt := range tests {
		var calls []string
		m := openCompose(t)
		m.source = fakeSource{calls: &calls}
		projects := []docker.Project{{Name: "sklep", Containers: 2, Active: tt.active, ConfigFiles: file}}
		m = update(update(m, projectsMsg{projects: projects}), tt.key)
		if m.confirm == nil || !strings.Contains(m.confirm.question, "sklep") {
			t.Fatalf("%s: brak pytania", tt.want)
		}
		next, cmd := update(m, keyLeft).Update(keyEnter)
		done := cmd()
		if !slices.Equal(calls, []string{tt.want}) {
			t.Errorf("wywołania %v, oczekiwano %q", calls, tt.want)
		}
		if v := next.(Model).View().Content; !strings.Contains(v, "anie…") {
			t.Errorf("%s: nie widać trwającej operacji", tt.want)
		}
		if _, cmd := next.Update(done); cmd == nil {
			t.Errorf("%s: lista się nie odświeża", tt.want)
		}
	}
}

// Skróty mają się mieścić w 80 kolumnach bez ucinania, w każdym widoku.
func TestHelpFits(t *testing.T) {
	list := listWith(fakeSource{}, docker.Container{ID: "x"})
	logs := update(list, tea.KeyPressMsg{Code: 'l', Text: "l"})
	details := update(list, keyEnter)
	failed := list
	failed.showError("coś poszło nie tak")
	defer logs.view.close()
	defer details.view.close()
	for name, m := range map[string]Model{
		"kontenery": list, "obrazy": imagesWith(fakeSource{}), "compose": openCompose(t), "błąd": failed, "wolumeny": volumesWith(fakeSource{}), "sieci": networksWith(fakeSource{}), "formularz kontenera": openCreate(t, fakeSource{}), "zmienne": update(openCreate(t, fakeSource{}), keyTab), "wybór sieci": update(update(openCreate(t, fakeSource{}), keyTab), keyTab), "formularz": openForm(t, fakeSource{}), "kontenery projektu": update(openCompose(t), keyEnter), "logi": logs, "opis": details,
		"menu": update(list, keyTab), "pytanie": update(list, keyS),
	} {
		for _, all := range []bool{false, true} {
			m.help.ShowAll = all
			m.layout()
			if f := m.footer(); strings.Contains(f, "…") || lipgloss.Width(f) > 80 {
				t.Errorf("%s (pełna: %t): ucięte skróty:\n%s", name, all, f)
			}
		}
	}
}

func TestRemoveImage(t *testing.T) {
	d := keyCtrlD
	free := docker.Image{ID: "a", Repository: "app", Tag: "1"}
	used := docker.Image{ID: "b", Repository: "db", Tag: "1", Containers: 1}

	var calls []string
	m := update(imagesWith(fakeSource{calls: &calls}, free, used), d)
	if !strings.Contains(m.View().Content, "Usunąć obraz app:1?") {
		t.Fatal("nie widać pytania")
	}
	next, cmd := update(m, keyLeft).Update(keyEnter)
	m = next.(Model)
	if !strings.Contains(m.View().Content, "usuwanie…") {
		t.Error("nie widać trwającego usuwania")
	}
	done := cmd()
	if !slices.Equal(calls, []string{"rmi app:1"}) {
		t.Errorf("wywołania %v", calls)
	}
	next, cmd = m.Update(done)
	if cmd == nil {
		t.Error("po usunięciu lista się nie odświeża")
	}
	// Odpowiedź z listy kontenerów nie kończy operacji na obrazie.
	m = update(next.(Model), containersMsg{})
	if len(m.actions) != 1 {
		t.Error("lista kontenerów usunęła operację na obrazie")
	}
	m = update(m, imagesMsg{images: []docker.Image{used}})
	if len(m.actions) != 0 {
		t.Error("operacja nie została zakończona")
	}

	m = update(m, d)
	if m.confirm != nil || !strings.Contains(m.View().Content, "Obrazu db:1 używają kontenery (1)") {
		t.Error("używany obraz powinien dać komunikat")
	}

	// Usunięcie jednej z kilku nazw jest dozwolone, ale pytanie to wyjaśnia.
	other := used
	other.Tag = "2"
	m = update(imagesWith(fakeSource{}, used, other), d)
	if m.confirm == nil || !strings.Contains(m.confirm.question, "Sam obraz zostanie") {
		t.Error("pytanie nie mówi o pozostałych nazwach")
	}
}

func TestActionLabelStaysUntilFreshList(t *testing.T) {
	old := containersMsg{containers: []docker.Container{{ID: "x", Status: "Up", Active: true}}}
	m := listWith(fakeSource{}, old.containers[0])
	next, cmd := update(update(m, keyS), keyLeft).Update(keyEnter)
	m = update(next.(Model), tickMsg{}) // zapytanie wysłane przed końcem operacji
	m = update(m, cmd())

	next, cmd = m.Update(old)
	m = next.(Model)
	if cmd == nil {
		t.Error("po nieaktualnej liście nie ma ponownego zapytania")
	}
	if !strings.Contains(m.View().Content, "zatrzymywanie") {
		t.Error("nieaktualna lista usunęła opis operacji")
	}

	m = update(m, containersMsg{containers: []docker.Container{{ID: "x", Status: "Exited"}}})
	if v := m.View().Content; strings.Contains(v, "zatrzymywanie") || !strings.Contains(v, "Exited") {
		t.Error("świeża lista nie pokazała wyniku operacji")
	}
}

func TestActionError(t *testing.T) {
	m := listWith(fakeSource{err: errors.New("port zajęty " + strings.Repeat("x ", 500))}, docker.Container{ID: "x", Name: "web"})
	next, cmd := update(update(m, keyS), keyLeft).Update(keyEnter)
	m = update(next.(Model), cmd())
	if !strings.Contains(m.View().Content, "Nie udało się uruchomić kontenera web: port") {
		t.Error("błędu nie widać")
	}
	if w, h := lipgloss.Size(m.View().Content); w != 80 || h != 24 {
		t.Errorf("rozmiar %dx%d, oczekiwano 80x24", w, h)
	}
	if !strings.Contains(m.View().Content, "OK") {
		t.Error("długi błąd zasłonił przycisk")
	}
	if m = update(m, keyS); len(m.notices) != 1 || m.confirm != nil {
		t.Error("inne klawisze działają mimo otwartego błędu")
	}
	m = update(m, keyEnter)
	if strings.Contains(m.View().Content, "Nie udało się") || m.view != nil {
		t.Error("enter nie zamknął błędu")
	}
}
