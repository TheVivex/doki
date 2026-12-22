package tui

import (
	"errors"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"doki/internal/docker"
)

func TestVolumeView(t *testing.T) {
	m := update(volumesWith(fakeSource{}, docker.Volume{Name: "dane"}), keyEnter)
	v, ok := m.view.(*volumeView)
	if !ok {
		t.Fatal("enter nie otwiera szczegółów")
	}
	defer v.close()
	m = update(m, volumeMsg{view: v, details: docker.VolumeDetails{
		Name: "dane", Driver: "local", Mountpoint: "/var/lib/dane", Options: []string{"type=nfs"},
		Users: []docker.VolumeUser{{Container: "db", Status: "Up 1 hour", Destination: "/data", ReadOnly: true}},
	}})
	if !strings.Contains(m.View().Content, "liczenie…") {
		t.Error("nie widać, że rozmiar jest liczony")
	}
	next, cmd := m.Update(volumeSizeMsg{view: v, size: 47965405})
	m = next.(Model)
	if cmd != nil {
		t.Error("rozmiar ma być liczony tylko raz")
	}
	text := ansi.Strip(m.View().Content)
	for _, want := range []string{"48 MB", "/var/lib/dane", "db", "/data (tylko odczyt)", "type=nfs"} {
		if !strings.Contains(text, want) {
			t.Errorf("brak %q w:\n%s", want, text)
		}
	}
	if w, h := lipgloss.Size(m.View().Content); w != 80 || h != 24 {
		t.Errorf("rozmiar %dx%d, oczekiwano 80x24", w, h)
	}
	m = update(m, volumeSizeMsg{view: v, err: errors.New("awaria")})
	if !strings.Contains(m.View().Content, "nieznany: awaria") {
		t.Error("nie widać błędu liczenia rozmiaru")
	}
	m = update(m, keyEsc)
	if _, cmd := m.Update(volumeMsg{view: v}); m.view != nil || v.ctx.Err() == nil || cmd != nil {
		t.Error("esc nie kończy pobierania danych")
	}
}
