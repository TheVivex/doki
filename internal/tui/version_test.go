package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestHeaderVersion(t *testing.T) {
	for _, tt := range []struct {
		version, want string
		width         int
	}{
		{"0.1.0", "v0.1.0", 80},
		{"dev", "dev", 80},
		{"0.1.0", "", 12}, // brak miejsca
	} {
		m := update(New(fakeSource{}).WithVersion(tt.version), tea.WindowSizeMsg{Width: tt.width, Height: 24})
		header := ansi.Strip(m.header())
		if w, h := lipgloss.Size(header); w != tt.width || h != 1 {
			t.Errorf("szerokość %d: nagłówek %dx%d", tt.width, w, h)
		}
		if tt.want == "" && strings.Contains(header, "0.1") || !strings.HasSuffix(strings.TrimSpace(header), tt.want) {
			t.Errorf("wersja %q, szerokość %d: nagłówek %q", tt.version, tt.width, header)
		}
	}
}
