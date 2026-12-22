package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"doki/internal/docker"
)

// clickOn klika w ostatnie wystąpienie tekstu na ekranie.
func clickOn(t *testing.T, m Model, text string) (Model, tea.Cmd) {
	t.Helper()
	lines := strings.Split(ansi.Strip(m.View().Content), "\n")
	for y, line := range slices.Backward(lines) {
		if i := strings.LastIndex(line, text); i >= 0 {
			m.lastClick = time.Time{} // to nie jest dwuklik
			next, cmd := m.Update(tea.MouseClickMsg{X: lipgloss.Width(line[:i]), Y: y, Button: tea.MouseLeft})
			return next.(Model), cmd
		}
	}
	t.Fatalf("na ekranie nie ma %q", text)
	return m, nil
}

func manyContainers() containersMsg {
	var msg containersMsg
	for i := range 60 {
		msg.containers = append(msg.containers, docker.Container{ID: fmt.Sprint(i), Name: fmt.Sprintf("kontener-%02d", i), Active: true})
	}
	return msg
}

// Klik musi trafić w widoczny wiersz przy każdym położeniu przewiniętej listy.
func TestClickOpensRow(t *testing.T) {
	t.Parallel()
	// Małe okno (7 widocznych wierszy) i 25 elementów: lista przewija się przez
	// wszystkie położenia, a test zostaje szybki.
	const height, items = 12, 25
	msg := manyContainers()
	msg.containers = msg.containers[:items]
	m := update(listWith(fakeSource{}, docker.Container{}), msg)
	m = update(m, tea.WindowSizeMsg{Width: 80, Height: height})
	checked := 0
	moves := []tea.KeyPressMsg{{Code: tea.KeyHome}}
	moves = append(moves, slices.Repeat([]tea.KeyPressMsg{keyDown}, items+2)...)
	moves = append(moves, slices.Repeat([]tea.KeyPressMsg{{Code: tea.KeyUp}}, items+2)...)
	moves = append(moves, tea.KeyPressMsg{Code: tea.KeyPgDown}, tea.KeyPressMsg{Code: tea.KeyPgDown}, tea.KeyPressMsg{Code: tea.KeyPgUp})
	for step, k := range moves {
		m = update(m, k)
		lines := strings.Split(ansi.Strip(m.View().Content), "\n")
		for _, y := range []int{listTop, 6, height - 3} {
			i := strings.Index(lines[y], "kontener-")
			if i < 0 {
				continue
			}
			want := lines[y][i : i+len("kontener-00")]
			c := m
			c.lastClick = time.Time{}
			c = update(c, tea.MouseClickMsg{X: 5, Y: y, Button: tea.MouseLeft})
			v, ok := c.view.(*detailsView)
			if !ok || v.container.Name != want {
				t.Fatalf("krok %d, wiersz %d: nie otwarto %s", step, y, want)
			}
			v.close()
			checked++
		}
	}
	if checked != 3*len(moves) {
		t.Errorf("sprawdzono %d kliknięć zamiast %d", checked, 3*len(moves))
	}
}

func TestClickIgnored(t *testing.T) {
	m := listWith(fakeSource{}, docker.Container{ID: "1", Name: "web", Active: true})
	for name, msg := range map[string]tea.MouseClickMsg{
		"nagłówek tabeli": {X: 5, Y: 2, Button: tea.MouseLeft},
		"pod listą":       {X: 5, Y: 10, Button: tea.MouseLeft},
		"ramka":           {X: 0, Y: 3, Button: tea.MouseLeft},
		"prawy przycisk":  {X: 5, Y: 3, Button: tea.MouseRight},
	} {
		if update(m, msg).view != nil {
			t.Errorf("%s: klik otworzył opis", name)
		}
	}
	// Dwuklik w projekt otwiera jego kontenery, ale nie opis pierwszego z nich.
	p := update(openCompose(t), containersMsg{containers: []docker.Container{{ID: "1", Project: "sklep"}}})
	click := tea.MouseClickMsg{X: 5, Y: listTop, Button: tea.MouseLeft}
	p = update(update(p, click), click)
	if p.project != "sklep" || p.view != nil {
		t.Error("drugi klik dwukliku nie został pominięty")
	}
}

func TestClickPopups(t *testing.T) {
	var calls []string
	m := update(listWith(fakeSource{calls: &calls}, docker.Container{ID: "x", Name: "Tak", Active: true}), keyS)
	if same, _ := clickOn(t, m, "Zatrzymać kontener"); same.confirm == nil {
		t.Error("klik w treść pytania je zamyka")
	}
	if no, cmd := clickOn(t, m, "Nie"); no.confirm != nil || cmd != nil {
		t.Error("klik w Nie nie anuluje")
	}
	yes, cmd := clickOn(t, m, "Tak  ")
	if yes.confirm != nil || cmd == nil {
		t.Fatal("klik w Tak nie potwierdza")
	}
	cmd()
	if !slices.Equal(calls, []string{"stop x"}) {
		t.Errorf("wywołania %v", calls)
	}

	m.confirm = nil
	m.showError("coś")
	if ok, _ := clickOn(t, m, "OK"); len(ok.notices) != 0 {
		t.Error("klik w OK nie zamyka błędu")
	}

	menu := update(openCompose(t), keyTab)
	for s, name := range sectionNames {
		if got, _ := clickOn(t, menu, name); got.menu != nil || got.section != section(s) {
			t.Errorf("klik w %s wybrał %d", name, got.section)
		}
	}
}

func TestClickForm(t *testing.T) {
	m := openForm(t, fakeSource{})
	m, _ = clickOn(t, m, "Podsieć")
	if m.form.focus != fieldSubnet {
		t.Error("klik nie przechodzi do pola")
	}
	m, _ = clickOn(t, m, "Nie")
	if !m.form.internal {
		t.Error("klik w Nie nie wyłącza internetu")
	}
	m, _ = clickOn(t, m, "Nazwa")
	m, cmd := clickOn(t, typeText(m, "nowa"), "Utwórz")
	if cmd == nil || !m.form.busy {
		t.Error("klik w Utwórz nie wysyła formularza")
	}
}

func TestWheel(t *testing.T) {
	m := update(listWith(fakeSource{}, docker.Container{}), manyContainers())
	m = update(m, tea.KeyPressMsg{Code: tea.KeyHome})
	m = update(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if c := m.containers.table.Cursor(); c != wheelLines {
		t.Errorf("kursor %d po ruchu kółkiem", c)
	}
	logs := update(m, tea.KeyPressMsg{Code: 'l', Text: "l"})
	defer logs.view.close()
	logs = update(logs, logsMsg{stream: logsOf(logs).stream, lines: numbered(0, 200)})
	logs = update(logs, tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if logsOf(logs).viewport.AtBottom() {
		t.Error("kółko nie przewija logów")
	}
}
