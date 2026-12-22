package tui

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// shellMsg przychodzi po zamknięciu terminala kontenera.
type shellMsg struct {
	name string
	err  error
}

// openShell oddaje ekran powłoce w zaznaczonym kontenerze. Aplikacja wraca,
// gdy powłoka się zakończy.
func (m *Model) openShell() tea.Cmd {
	c, ok := m.containers.selected()
	if !ok {
		return nil
	}
	if !c.Active {
		m.showError(fmt.Sprintf("Kontener %s nie działa. Uruchom go (s), żeby otworzyć terminal.", c.Name))
		return nil
	}
	cmd := m.source.ShellCommand(c.ID, c.Name)
	// Przy --tty wyjście kontenera idzie na stdout, a na stderr
	// tylko błędy samego programu docker.
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return shellMsg{name: c.Name, err: shellError(err, stderr.String())}
	})
}

// shellError opisuje, dlaczego terminal się nie otworzył lub został przerwany.
func shellError(err error, stderr string) error {
	if err == nil {
		return nil
	}
	if text := strings.Join(strings.Fields(ansi.Strip(stderr)), " "); text != "" {
		return errors.New(text)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return err
	}
	// Powód docker wypisuje wtedy na stdout, czyli poza naszym zasięgiem.
	if code := exit.ExitCode(); code != 126 && code != 127 {
		return fmt.Errorf("połączenie przerwane (kod %d)", code)
	}
	return errors.New("w kontenerze nie ma powłoki sh")
}
