package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"doki/internal/docker"
)

func TestProjectView(t *testing.T) {
	m := update(openCompose(t), tea.KeyPressMsg{Code: 'd', Text: "d"})
	v, ok := m.view.(*projectView)
	if !ok {
		t.Fatal("d nie otwiera podsumowania")
	}
	defer v.close()

	m = update(m, projectMsg{view: v, containers: []docker.Details{
		{ID: "1", Service: "db", Name: "sklep-db-1", State: "running", Health: "healthy", Active: true, MemoryLimit: 1 << 20,
			Networks: []docker.Network{{Name: "siec", IPs: []string{"172.20.0.2/16"}}},
			Mounts:   []docker.Mount{{Type: "volume", Name: "dane", Destination: "/data"}}},
		{ID: "2", Service: "web", Name: "sklep-web-1", State: "running", Active: true, Ports: "80→80/tcp",
			Networks: []docker.Network{{Name: "siec", IPs: []string{"172.20.0.3/16"}}}},
		{ID: "3", Service: "zadanie", Name: "sklep-zadanie-1", State: "exited", ExitCode: 2, Finished: time.Now()},
	}})
	m = update(m, projectStatsMsg{view: v, stats: map[string]docker.Stats{
		"1": {CPUPercent: 50, CPUs: 4, Memory: 512 << 10, MemoryLimit: 1 << 20, Pids: 2},
		"2": {CPUPercent: 150, CPUs: 4, Memory: 512 << 10, MemoryLimit: 4 << 20, Pids: 3},
	}})
	text := ansi.Strip(strings.Join(v.render(76), "\n"))
	for _, want := range []string{
		"częściowo (2/3)",
		"50.0%  2.00 z 4 rdzeni", // suma: 0.5 + 1.5 rdzenia
		"25.0%  1.0 MiB z 4.0 MiB",
		"running (healthy)", "exited, kod wyjścia 2",
		"db 172.20.0.2/16", "web 172.20.0.3/16",
		"/data (volume, odczyt i zapis)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("brak %q w:\n%s", want, text)
		}
	}
	if w, h := lipgloss.Size(m.View().Content); w != 80 || h != 24 {
		t.Errorf("rozmiar %dx%d, oczekiwano 80x24", w, h)
	}

	m = update(m, projectMsg{view: v, err: errors.New("x")})
	if s := m.View().Content; !strings.Contains(s, "dane nieaktualne") || !strings.Contains(s, "sklep") {
		t.Error("po błędzie mają zostać ostatnie dane z ostrzeżeniem")
	}
	m = update(m, projectMsg{view: v})
	if !strings.Contains(m.View().Content, "nie ma już kontenerów") {
		t.Error("brak informacji o projekcie bez kontenerów")
	}
	m = update(m, keyEsc)
	if _, cmd := m.Update(projectMsg{view: v}); m.view != nil || v.ctx.Err() == nil || cmd != nil {
		t.Error("esc nie kończy pobierania danych")
	}
}

func TestProjectContainers(t *testing.T) {
	all := containersMsg{containers: []docker.Container{
		{ID: "1", Name: "obcy", Active: true},
		{ID: "2", Name: "sklep-db", Active: true, Project: "sklep"},
		{ID: "3", Name: "sklep-web", Project: "sklep"},
	}}
	names := func(m Model) (out []string) {
		for _, c := range m.containers.items {
			out = append(out, c.Name)
		}
		return out
	}
	project := []string{"sklep-db", "sklep-web"}

	m := update(update(openCompose(t), all), keyEnter)
	if got := names(m); !slices.Equal(got, project) {
		t.Fatalf("kontenery %v", got)
	}
	if v := m.View().Content; !strings.Contains(v, "projekt sklep · kontenery: 2, działające: 1") || strings.Contains(v, "obcy") {
		t.Errorf("zły ekran:\n%s", v)
	}
	// Odświeżenie nie może zgubić zawężenia, a akcje mają dotyczyć widocznego wiersza.
	m = update(m, all)
	if got := names(m); !slices.Equal(got, project) {
		t.Errorf("po odświeżeniu kontenery %v", got)
	}
	if q := update(m, keyS).confirm; q == nil || !strings.Contains(q.question, "sklep-db") {
		t.Error("s nie dotyczy zaznaczonego kontenera projektu")
	}
	details := update(m, keyEnter)
	if _, ok := details.view.(*detailsView); !ok {
		t.Fatal("enter nie otwiera opisu kontenera")
	}
	if back := update(details, keyEsc); back.project != "sklep" || back.view != nil {
		t.Error("esc z opisu ma wrócić do kontenerów projektu")
	}

	if back := update(m, keyEsc); back.section != sectionCompose || back.project != "" {
		t.Error("esc nie wraca do listy projektów")
	}
	if menu := update(m, keyTab).menu; menu.cursor != int(sectionCompose) {
		t.Errorf("menu stoi na pozycji %d zamiast na Compose", menu.cursor)
	}
	m = chooseSection(m, sectionContainers)
	if got := names(m); m.section != sectionContainers || len(got) != 3 {
		t.Errorf("pełna lista ma %v", got)
	}
}
