package tui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

// editorMsg przychodzi po zamknięciu edytora.
type editorMsg struct {
	project docker.Project
	changed bool // zapisano inną treść niż przed otwarciem
	err     error
}

// openComposeFile oddaje ekran edytorowi z plikami zaznaczonego projektu.
func (m *Model) openComposeFile() tea.Cmd {
	p, ok := m.projects.selected()
	if !ok {
		return nil
	}
	if m.actions[projectKey(p)] != nil {
		m.showError(fmt.Sprintf("Na projekcie %s trwa operacja. Poczekaj, aż się skończy.", p.Name))
		return nil
	}
	files, err := composeFiles(p.ConfigFiles)
	if err != nil {
		m.showError(fmt.Sprintf("Projekt %s: %v", p.Name, err))
		return nil
	}
	cmd, err := editorCommand(files)
	if err != nil {
		m.showError(err.Error())
		return nil
	}
	before, err := readFiles(files)
	if err != nil {
		m.showError(err.Error())
		return nil
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return editorMsg{project: p, err: fmt.Errorf("Edytor zakończył się błędem: %w", err)}
		}
		after, err := readFiles(files)
		return editorMsg{project: p, changed: !slices.Equal(before, after), err: err}
	})
}

func readFiles(files []string) ([]string, error) {
	var out []string
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		out = append(out, string(data))
	}
	return out, nil
}

// handleEditor wdraża projekt, jeśli jego plik się zmienił.
func (m *Model) handleEditor(msg editorMsg) tea.Cmd {
	switch {
	case msg.err != nil:
		m.showError(msg.err.Error())
	case msg.changed:
		return m.applyProject(msg.project)
	}
	return m.refresh()
}

// composeFiles rozdziela ścieżki z etykiety i sprawdza, czy pliki istnieją.
// Bez tego edytor otworzyłby pusty, nowy plik.
func composeFiles(paths string) ([]string, error) {
	if paths == "" {
		return nil, errors.New("Docker nie podaje ścieżki do pliku compose")
	}
	files := strings.Split(paths, ",")
	for _, f := range files {
		info, err := os.Stat(f)
		switch {
		case errors.Is(err, os.ErrNotExist):
			return nil, fmt.Errorf("na tym komputerze nie ma pliku %s", f)
		case err != nil:
			return nil, err
		case !info.Mode().IsRegular():
			return nil, fmt.Errorf("%s nie jest zwykłym plikiem", f)
		}
	}
	return files, nil
}

// editorCommand wybiera edytor: $VISUAL, $EDITOR albo pierwszy z popularnych.
func editorCommand(files []string) (*exec.Cmd, error) {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if editor := strings.TrimSpace(os.Getenv(name)); editor != "" {
			// Zmienna może zawierać argumenty, np. „code --wait”, więc
			// rozwija ją powłoka, tak jak w git.
			args := append([]string{"-c", editor + ` "$@"`, "sh"}, files...)
			return exec.Command("sh", args...), nil
		}
	}
	for _, editor := range []string{"nano", "vim", "vi"} {
		if path, err := exec.LookPath(editor); err == nil {
			return exec.Command(path, files...), nil
		}
	}
	return nil, errors.New("Nie znaleziono edytora. Ustaw zmienną EDITOR.")
}
