package tui

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"doki/internal/docker"
)

type fakeSource struct {
	calls *[]string
	err   error
}

func (f fakeSource) call(name, id string) error {
	if f.calls != nil {
		*f.calls = append(*f.calls, name+" "+id)
	}
	return f.err
}

func (f fakeSource) Images(context.Context) ([]docker.Image, error) {
	return []docker.Image{{ID: "i1", Repository: "nginx", Tag: "latest", Size: 224879870, Containers: 2}}, f.err
}

func (f fakeSource) Projects(context.Context) ([]docker.Project, error) {
	return []docker.Project{
		{Name: "sklep", Services: []string{"db", "web"}, Containers: 3, Active: 2, ConfigFiles: "/srv/compose.yml"},
	}, f.err
}

func (f fakeSource) StartProject(_ context.Context, name string) error {
	return f.call("compose start", name)
}

func (f fakeSource) StopProject(_ context.Context, name string) error {
	return f.call("compose stop", name)
}

func (f fakeSource) RestartProject(_ context.Context, name string) error {
	return f.call("compose restart", name)
}

func (f fakeSource) DescribeProject(context.Context, string) ([]docker.Details, error) {
	return nil, f.err
}

func (f fakeSource) ProjectStats(context.Context, string) (map[string]docker.Stats, error) {
	return nil, f.err
}

func (f fakeSource) ApplyProject(_ context.Context, p docker.Project) error {
	return f.call("compose up", p.Name)
}

func (f fakeSource) ResetProject(_ context.Context, p docker.Project) error {
	return f.call("compose reset", p.Name)
}

func (f fakeSource) CreateContainer(_ context.Context, n docker.NewContainer) (string, error) {
	return "nowy", f.call("create", fmt.Sprintf("%s %s %v %s", n.Image, n.Name, n.Env, n.Network))
}

func (f fakeSource) DownProject(_ context.Context, name string) error {
	return f.call("compose down", name)
}

func (f fakeSource) Remove(_ context.Context, id string) error { return f.call("rm", id) }

func (f fakeSource) Volumes(context.Context) ([]docker.Volume, error) { return nil, f.err }

func (f fakeSource) DescribeVolume(context.Context, string) (docker.VolumeDetails, error) {
	return docker.VolumeDetails{}, f.err
}

func (f fakeSource) VolumeSize(context.Context, string) (int64, error) { return 0, f.err }

func (f fakeSource) Networks(context.Context) ([]docker.NetworkInfo, error) { return nil, f.err }

func (f fakeSource) DescribeNetwork(context.Context, string) (docker.NetworkDetails, error) {
	return docker.NetworkDetails{}, f.err
}

func (f fakeSource) CreateNetwork(_ context.Context, n docker.NewNetwork) (string, error) {
	return "nowa", f.call("network create", fmt.Sprintf("%s %v %t", n.Name, n.Subnet, n.Internal))
}

func (f fakeSource) RemoveNetwork(_ context.Context, id string) error {
	return f.call("network rm", id)
}

func (f fakeSource) RemoveVolume(_ context.Context, name string) error {
	return f.call("volume rm", name)
}

func (f fakeSource) RemoveImage(_ context.Context, ref string) error { return f.call("rmi", ref) }

func (f fakeSource) ShellCommand(string, string) *exec.Cmd { return exec.Command("true") }

func (f fakeSource) Describe(context.Context, string) (docker.Details, error) {
	return docker.Details{}, f.err
}

func (f fakeSource) Usage(context.Context, []string) map[string]docker.Usage { return nil }

func (f fakeSource) Stats(context.Context, string) (docker.Stats, error) {
	return docker.Stats{}, f.err
}

func (f fakeSource) Start(_ context.Context, id string) error   { return f.call("start", id) }
func (f fakeSource) Stop(_ context.Context, id string) error    { return f.call("stop", id) }
func (f fakeSource) Restart(_ context.Context, id string) error { return f.call("restart", id) }

func (fakeSource) Containers(context.Context) ([]docker.Container, error) {
	return nil, nil
}

func (fakeSource) FollowLogs(ctx context.Context, _ string, _ int, _ chan<- docker.LogLine) error {
	<-ctx.Done()
	return ctx.Err()
}

func (f fakeSource) FollowProjectLogs(ctx context.Context, name string, _ int, _ chan<- docker.LogLine) error {
	_ = f.call("compose logs", name)
	<-ctx.Done()
	return ctx.Err()
}

func update(m Model, msg tea.Msg) Model {
	next, _ := m.Update(msg)
	return next.(Model)
}

func TestLayoutFillsWindow(t *testing.T) {
	many := make([]docker.Container, 50)
	for i := range many {
		many[i] = docker.Container{ID: "0123456789abcdef", Name: strings.Repeat("n", 60), Image: "obraz"}
	}
	states := map[string]containersMsg{
		"pusta lista": {},
		"długa lista": {containers: many},
		"długi błąd":  {err: errors.New(strings.Repeat("błąd ", 1000))},
	}
	for name, msg := range states {
		m := update(New(fakeSource{}), tea.WindowSizeMsg{Width: 80, Height: 24})
		m = update(m, msg)
		for _, helpKind := range []string{"krótka pomoc", "pełna pomoc"} {
			if w, h := lipgloss.Size(m.View().Content); w != 80 || h != 24 {
				t.Errorf("%s, %s: rozmiar %dx%d, oczekiwano 80x24", name, helpKind, w, h)
			}
			m = update(m, tea.KeyPressMsg{Code: '?', Text: "?"})
		}
	}
}

func TestSelectionFollowsContainer(t *testing.T) {
	a, b, c := docker.Container{ID: "a"}, docker.Container{ID: "b"}, docker.Container{ID: "c"}
	m := update(New(fakeSource{}), tea.WindowSizeMsg{Width: 80, Height: 24})
	m = update(m, containersMsg{containers: []docker.Container{b, c}})
	m = update(m, tea.KeyPressMsg{Code: tea.KeyDown})

	steps := []struct {
		containers []docker.Container
		cursor     int
	}{
		{[]docker.Container{a, b, c}, 2}, // nowy kontener przed zaznaczonym
		{[]docker.Container{a, b}, 1},    // zaznaczony zniknął
	}
	for _, s := range steps {
		m = update(m, containersMsg{containers: s.containers})
		if got := m.containers.table.Cursor(); got != s.cursor {
			t.Errorf("kursor %d, oczekiwano %d", got, s.cursor)
		}
	}

	// Po opróżnieniu listy zaznaczenie ma wrócić na pierwszy wiersz.
	m = update(m, containersMsg{})
	m = update(m, containersMsg{containers: []docker.Container{a}})
	if got := m.containers.table.Cursor(); got != 0 {
		t.Errorf("kursor %d po ponownym zapełnieniu listy, oczekiwano 0", got)
	}
}

func TestRefreshDoesNotOverlap(t *testing.T) {
	r := tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}
	m := New(fakeSource{})
	if _, cmd := m.Update(r); cmd != nil {
		t.Error("odświeżenie wystartowało mimo trwającego zapytania")
	}
	m = update(m, containersMsg{})
	if _, cmd := m.Update(r); cmd == nil {
		t.Error("odświeżenie nie wystartowało")
	}
}

func TestQuit(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{{Code: 'q', Text: "q"}, {Code: 'c', Mod: tea.ModCtrl}} {
		_, cmd := New(fakeSource{}).Update(k)
		if cmd == nil {
			t.Fatalf("%s: brak polecenia wyjścia", k)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s: polecenie nie kończy programu", k)
		}
	}
}
