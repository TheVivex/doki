package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"doki/internal/docker"
)

// chooseSection przechodzi do listy przez menu, niezależnie od kolejności pozycji.
func chooseSection(m Model, s section) Model {
	m = update(m, keyTab)
	for range sectionNames {
		if m.menu.cursor == int(s) {
			break
		}
		m = update(m, keyTab)
	}
	return update(m, keyEnter)
}

func networksWith(source Source, networks ...docker.NetworkInfo) Model {
	m := update(New(source), tea.WindowSizeMsg{Width: 80, Height: 24})
	return update(chooseSection(m, sectionNetworks), networksMsg{networks: networks})
}

func TestNetworks(t *testing.T) {
	d := tea.KeyPressMsg{Code: 'd', Text: "d"}
	builtin := docker.NetworkInfo{ID: "0", Name: "bridge", Driver: "bridge", Builtin: true}
	used := docker.NetworkInfo{ID: "1", Name: "sklep", Driver: "bridge", Subnets: []string{"172.20.0.0/16"}, UsedBy: []string{"web"}}
	free := docker.NetworkInfo{ID: "2", Name: "wolna", Driver: "bridge"}

	var calls []string
	source := fakeSource{calls: &calls}
	v := networksWith(source, builtin, used, free).View().Content
	for _, want := range []string{"sieci: 3", "172.20.0.0/16", "web", "nieużywana"} {
		if !strings.Contains(v, want) {
			t.Errorf("brak %q w:\n%s", want, v)
		}
	}
	for want, n := range map[string]docker.NetworkInfo{"wbudowana": builtin, "używają kontenery: web": used} {
		if m := update(networksWith(source, n), d); m.confirm != nil || !strings.Contains(m.View().Content, want) {
			t.Errorf("%s: brak komunikatu %q", n.Name, want)
		}
	}
	_, cmd := update(update(networksWith(source, free), d), keyLeft).Update(keyEnter)
	cmd()
	if !slices.Equal(calls, []string{"network rm 2"}) {
		t.Errorf("wywołania %v", calls)
	}
}

func TestNetworkView(t *testing.T) {
	m := update(networksWith(fakeSource{}, docker.NetworkInfo{ID: "1", Name: "sklep"}), keyEnter)
	v, ok := m.view.(*networkView)
	if !ok {
		t.Fatal("enter nie otwiera szczegółów")
	}
	defer v.close()
	m = update(m, networkMsg{view: v, details: docker.NetworkDetails{
		NetworkInfo: docker.NetworkInfo{Name: "sklep", Driver: "bridge", Subnets: []string{"172.20.0.0/16"}},
		Internal:    true, Gateways: []string{"172.20.0.1"},
		Users: []docker.NetworkUser{{Container: "web", Status: "Up", Endpoint: docker.Network{IPs: []string{"172.20.0.2/16"}, Aliases: []string{"www"}}}},
	}})
	s := m.View().Content
	for _, want := range []string{"172.20.0.1", "sieć wewnętrzna", "172.20.0.2/16", "www"} {
		if !strings.Contains(s, want) {
			t.Errorf("brak %q w:\n%s", want, s)
		}
	}
	if w, h := lipgloss.Size(s); w != 80 || h != 24 {
		t.Errorf("rozmiar %dx%d, oczekiwano 80x24", w, h)
	}
	m = update(m, keyEsc)
	if _, cmd := m.Update(networkMsg{view: v}); m.view != nil || v.ctx.Err() == nil || cmd != nil {
		t.Error("esc nie kończy pobierania danych")
	}
}
