package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"doki/internal/docker"
)

func logsOf(m Model) *logsView { return m.view.(*logsView) }

func openLogs(t *testing.T) Model {
	t.Helper()
	m := update(New(fakeSource{}), tea.WindowSizeMsg{Width: 80, Height: 24})
	m = update(m, containersMsg{containers: []docker.Container{{ID: "a", Name: "web"}}})
	m = update(m, tea.KeyPressMsg{Code: 'l', Text: "l"})
	if m.view == nil {
		t.Fatal("logi się nie otworzyły")
	}
	t.Cleanup(logsOf(m).stream.cancel)
	return m
}

func numbered(from, to int) []docker.LogLine {
	var out []docker.LogLine
	for i := from; i < to; i++ {
		// Co druga linia zajmuje dwa wiersze ekranu.
		out = append(out, docker.LogLine{
			Time: time.Date(2026, 12, 22, 11, 11, 11, 803e6, time.Local),
			Text: fmt.Sprintf("linia %d", i) + strings.Repeat(" x", i%2*50),
		})
	}
	return out
}

func TestLogsFollowAndScroll(t *testing.T) {
	m := openLogs(t)
	s := logsOf(m).stream
	m = update(m, logsMsg{stream: s, lines: numbered(0, maxLogLines)})
	if !strings.Contains(m.View().Content, fmt.Sprintf("linia %d", maxLogLines-1)) {
		t.Error("widok nie podąża za końcem logów")
	}
	if w, h := lipgloss.Size(m.View().Content); w != 80 || h != 24 {
		t.Errorf("rozmiar %dx%d, oczekiwano 80x24", w, h)
	}

	// Po przewinięciu oglądany fragment nie może uciekać, także gdy
	// najstarsze linie są usuwane.
	m = update(m, tea.KeyPressMsg{Code: tea.KeyPgUp})
	before := logsOf(m).viewport.View()
	m = update(m, logsMsg{stream: s, lines: numbered(maxLogLines, maxLogLines+101)})
	if len(logsOf(m).lines) != maxLogLines {
		t.Errorf("w pamięci jest %d linii", len(logsOf(m).lines))
	}
	if logsOf(m).viewport.View() != before {
		t.Error("nowe linie przesunęły przewinięty widok")
	}

	m = update(m, tea.KeyPressMsg{Code: 'G', Text: "G"})
	if !logsOf(m).viewport.AtBottom() {
		t.Error("G nie wraca na koniec")
	}
}

func TestLogsClose(t *testing.T) {
	m := openLogs(t)
	s := logsOf(m).stream
	m = update(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.view != nil {
		t.Fatal("esc nie zamyka logów")
	}
	// Anulowany strumień musi się zakończyć, inaczej to polecenie zawiśnie.
	if msg := s.next()().(logsMsg); !msg.done {
		t.Error("strumień nie został zakończony")
	}

	// Spóźnione linie z poprzedniego widoku nie mogą trafić do nowego.
	m = update(m, tea.KeyPressMsg{Code: 'l', Text: "l"})
	defer logsOf(m).stream.cancel()
	m = update(m, logsMsg{stream: s, lines: []docker.LogLine{{Text: "stara"}}})
	if len(logsOf(m).lines) != 0 {
		t.Error("do widoku trafiły linie z zamkniętego strumienia")
	}
}

func TestLogsWithoutContainers(t *testing.T) {
	m := update(New(fakeSource{}), containersMsg{})
	if m = update(m, tea.KeyPressMsg{Code: 'l', Text: "l"}); m.view != nil {
		t.Error("logi otworzyły się bez kontenera")
	}
}

func TestLogsToggleTime(t *testing.T) {
	press := tea.KeyPressMsg{Code: 't', Text: "t"}
	stamp := logTimeStyle.Render("2026-12-22 11:11:11.803")
	m := openLogs(t)
	m = update(m, logsMsg{stream: logsOf(m).stream, lines: numbered(0, 200)})
	if strings.Contains(m.View().Content, stamp) {
		t.Error("czas widać przed włączeniem")
	}

	m = update(m, press)
	if !strings.Contains(m.View().Content, stamp) {
		t.Error("t nie pokazuje czasu w kolorze")
	}
	if !logsOf(m).viewport.AtBottom() {
		t.Error("włączenie czasu przerwało śledzenie końca")
	}
	if w, h := lipgloss.Size(m.View().Content); w != 80 || h != 24 {
		t.Errorf("rozmiar %dx%d, oczekiwano 80x24", w, h)
	}

	// Po przewinięciu na górze ekranu ma zostać ta sama linia.
	for range 3 {
		m = update(m, tea.KeyPressMsg{Code: tea.KeyPgUp})
	}
	logsOf(m).show(false, len(logsOf(m).wrapped)/2)
	top := func() string {
		for _, w := range strings.Fields(logsOf(m).wrapped[logsOf(m).viewport.YOffset()]) {
			if strings.Trim(w, "0123456789") == "" {
				return w
			}
		}
		return ""
	}
	before := top()
	m = update(m, press)
	if got := top(); before == "" || got != before {
		t.Errorf("na górze linia %q, wcześniej %q", got, before)
	}
	if strings.Contains(m.View().Content, stamp) {
		t.Error("drugie t nie ukrywa czasu")
	}
}

func TestProjectLogs(t *testing.T) {
	m := update(openCompose(t), tea.KeyPressMsg{Code: 'l', Text: "l"})
	if m.view == nil {
		t.Fatal("l nie otwiera logów projektu")
	}
	v := logsOf(m)
	defer v.close()

	m = update(m, logsMsg{stream: v.stream, lines: []docker.LogLine{{Container: "db-1", Text: "gotowa"}}})
	// Dłuższa nazwa poszerza kolumnę także dla wcześniejszych linii.
	m = update(m, logsMsg{stream: v.stream, lines: []docker.LogLine{
		{Container: "serwer-1", Text: strings.Repeat("x", 80)},
		{Container: strings.Repeat("n", 40), Text: "koniec"},
	}})
	want := []string{
		"db-1                 gotowa",
		"serwer-1             " + strings.Repeat("x", 55),
		strings.Repeat(" ", 21) + strings.Repeat("x", 25),
		strings.Repeat("n", 19) + "… koniec",
	}
	if got := ansi.Strip(strings.Join(v.wrapped, "\n")); got != strings.Join(want, "\n") {
		t.Errorf("otrzymano:\n%s", got)
	}
	screen := m.View().Content
	if w, h := lipgloss.Size(screen); w != 80 || h != 24 {
		t.Errorf("rozmiar %dx%d, oczekiwano 80x24", w, h)
	}
	if !strings.Contains(screen, "logi: projekt sklep") {
		t.Error("tytuł nie wskazuje projektu")
	}
	if m = update(m, keyEsc); m.view != nil || m.section != sectionCompose {
		t.Error("esc nie wraca do listy projektów")
	}
}
