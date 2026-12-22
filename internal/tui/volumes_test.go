package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

func volumesWith(source Source, volumes ...docker.Volume) Model {
	m := update(New(source), tea.WindowSizeMsg{Width: 80, Height: 24})
	for _, k := range []tea.KeyPressMsg{keyTab, keyDown, keyDown, keyDown, keyEnter} {
		m = update(m, k)
	}
	return update(m, volumesMsg{volumes: volumes})
}

func TestVolumes(t *testing.T) {
	d := tea.KeyPressMsg{Code: 'd', Text: "d"}
	anonymous := docker.Volume{Name: strings.Repeat("0123456789abcdef", 4)}
	used := docker.Volume{Name: "dane", Project: "sklep", UsedBy: []string{"db", "web"}}

	var calls []string
	m := volumesWith(fakeSource{calls: &calls}, anonymous, used)
	v := m.View().Content
	for _, want := range []string{"wolumeny: 2", "0123456789ab…", "nieużywany", "dane", "db, web", "sklep"} {
		if !strings.Contains(v, want) {
			t.Errorf("brak %q w:\n%s", want, v)
		}
	}

	m = update(m, d)
	if !strings.Contains(m.View().Content, "dane przepadną") {
		t.Fatal("pytanie nie ostrzega o utracie danych")
	}
	_, cmd := update(m, keyLeft).Update(keyEnter)
	cmd()
	if !slices.Equal(calls, []string{"volume rm " + anonymous.Name}) {
		t.Errorf("wywołania %v", calls)
	}

	m = update(volumesWith(fakeSource{}, used), d)
	if m.confirm != nil || !strings.Contains(m.View().Content, "używają kontenery: db, web") {
		t.Error("używany wolumen powinien dać komunikat")
	}
}
