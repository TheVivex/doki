package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"doki/internal/docker"
)

func openDetails(t *testing.T) (Model, *detailsView) {
	t.Helper()
	m := listWith(fakeSource{}, docker.Container{ID: "x", Name: "web", Active: true})
	m = update(m, keyEnter)
	d, ok := m.view.(*detailsView)
	if !ok {
		t.Fatal("opis się nie otworzył")
	}
	t.Cleanup(d.close)
	return m, d
}

func TestDetailsContent(t *testing.T) {
	m, d := openDetails(t)
	m = update(m, detailsMsg{view: d, details: docker.Details{
		ID: "x", Name: "web", Active: true, State: "running",
		CPULimit: 2, MemoryLimit: 512 << 20,
		Networks: []docker.Network{{Name: "siec", IPs: []string{"172.18.0.2/16"}}},
		Mounts:   []docker.Mount{{Type: "bind", Source: "/home/" + strings.Repeat("x", 200), Destination: "/data", ReadOnly: true}},
	}})
	m = update(m, statsMsg{view: d, stats: docker.Stats{CPUPercent: 50, CPUs: 8, Memory: 128 << 20, MemoryLimit: 512 << 20}})

	text := ansi.Strip(strings.Join(d.render(76), "\n"))
	for _, want := range []string{
		"25.0%  0.50 z 2 rdzeni", // procent liczony od limitu, nie od rdzeni hosta
		"25.0%  128.0 MiB z 512.0 MiB",
		"172.18.0.2/16",
		"/data (tylko odczyt)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("brak %q w:\n%s", want, text)
		}
	}
	for _, line := range d.render(76) {
		if lipgloss.Width(line) > 76 {
			t.Errorf("za szeroka linia: %q", line)
		}
	}
	if w, h := lipgloss.Size(m.View().Content); w != 80 || h != 24 {
		t.Errorf("rozmiar %dx%d, oczekiwano 80x24", w, h)
	}

	// Odświeżenie danych nie może przewinąć ekranu.
	m = update(m, tea.KeyPressMsg{Code: tea.KeyPgDown})
	offset := d.viewport.YOffset()
	update(m, statsMsg{view: d})
	if offset == 0 || d.viewport.YOffset() != offset {
		t.Errorf("przewinięcie %d, wcześniej %d", d.viewport.YOffset(), offset)
	}
}

func TestDetailsStopped(t *testing.T) {
	m, d := openDetails(t)
	m = update(m, statsMsg{view: d})
	update(m, detailsMsg{view: d, details: docker.Details{State: "exited"}})
	if text := strings.Join(d.render(76), "\n"); !strings.Contains(text, "Kontener nie działa.") {
		t.Error("zatrzymany kontener pokazuje zużycie")
	}
}

func TestDetailsError(t *testing.T) {
	m, d := openDetails(t)
	failed := detailsMsg{view: d, err: errors.New("nie ma takiego kontenera")}
	if v := update(m, failed).View().Content; !strings.Contains(v, "Nie udało się pobrać opisu") {
		t.Error("nie widać błędu")
	}
	m = update(m, detailsMsg{view: d, details: docker.Details{State: "running"}})
	if v := update(m, failed).View().Content; !strings.Contains(v, "dane nieaktualne") || !strings.Contains(v, "running") {
		t.Error("po błędzie mają zostać ostatnie dane z ostrzeżeniem")
	}
}

func TestDetailsClose(t *testing.T) {
	m, d := openDetails(t)
	m = update(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.view != nil || d.ctx.Err() == nil {
		t.Error("esc nie zamyka opisu")
	}
	// Spóźniona odpowiedź nie może uruchomić kolejnych zapytań.
	if _, cmd := m.Update(detailsMsg{view: d}); cmd != nil {
		t.Error("zamknięty widok dalej pobiera dane")
	}
}
