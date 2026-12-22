package tui

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

var keyI = tea.KeyPressMsg{Code: 'i', Text: "i"}

func TestShellKey(t *testing.T) {
	m := listWith(fakeSource{}, docker.Container{ID: "x", Name: "web", Active: true})
	if _, cmd := m.Update(keyI); cmd == nil {
		t.Error("i nie otwiera terminala")
	}

	m = listWith(fakeSource{}, docker.Container{ID: "x", Name: "web"})
	next, cmd := m.Update(keyI)
	if cmd != nil || !strings.Contains(next.(Model).View().Content, "Kontener web nie działa") {
		t.Error("zatrzymany kontener powinien dać komunikat zamiast terminala")
	}
}

func TestShellError(t *testing.T) {
	exit := exec.Command("sh", "-c", "exit 127").Run()
	if err := shellError(nil, "ostrzeżenie"); err != nil {
		t.Errorf("zwykłe wyjście potraktowane jak błąd: %v", err)
	}
	if err := shellError(exit, ""); err == nil || !strings.Contains(err.Error(), "nie ma powłoki") {
		t.Errorf("brak powłoki: %v", err)
	}
	killed := exec.Command("sh", "-c", "exit 137").Run()
	if err := shellError(killed, ""); err == nil || !strings.Contains(err.Error(), "137") {
		t.Errorf("przerwane połączenie: %v", err)
	}
	if err := shellError(exit, "OCI runtime\n  exec failed\n"); err == nil || err.Error() != "OCI runtime exec failed" {
		t.Errorf("błąd dockera: %v", err)
	}
	if err := shellError(exec.ErrNotFound, ""); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("brak programu docker: %v", err)
	}
}
