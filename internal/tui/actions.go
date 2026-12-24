package tui

import (
	"cmp"
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

// actionTimeout jest długi, bo kontener może mieć własny, długi czas zatrzymania.
const actionTimeout = 2 * time.Minute

// applyTimeout zostawia czas na pobranie lub zbudowanie obrazów.
const applyTimeout = 30 * time.Minute

// action to operacja w toku, widoczna na liście przy swoim elemencie.
type action struct {
	section section
	label   string
	done    bool // skończona, ale lista jeszcze nie pokazuje jej wyniku
}

// actionMsg niesie wynik operacji.
type actionMsg struct {
	id   string
	info string // co pokazać po powodzeniu
	err  error
}

// operation opisuje operację, o którą aplikacja pyta użytkownika.
type operation struct {
	section  section
	id       string // element listy
	question string
	label    string        // co widać na liście w trakcie
	failure  string        // początek komunikatu o błędzie
	success  string        // wiadomość po powodzeniu; puste, gdy wynik widać na liście
	timeout  time.Duration // zero oznacza actionTimeout
	run      func(context.Context) error
}

// askToggle pyta o zatrzymanie aktywnego kontenera albo uruchomienie zatrzymanego.
func (m *Model) askToggle() {
	c, ok := m.containers.selected()
	switch {
	case !ok:
	case c.Active:
		m.askContainer(c, "Zatrzymać", "zatrzymywanie…", "zatrzymać", m.source.Stop)
	default:
		m.askContainer(c, "Uruchomić", "uruchamianie…", "uruchomić", m.source.Start)
	}
}

func (m *Model) askRestart() {
	if c, ok := m.containers.selected(); ok {
		m.askContainer(c, "Zrestartować", "restartowanie…", "zrestartować", m.source.Restart)
	}
}

// askRemoveContainer pyta o usunięcie zaznaczonego kontenera.
func (m *Model) askRemoveContainer() {
	c, ok := m.containers.selected()
	switch {
	case !ok || m.actions[c.ID] != nil:
	case c.Active:
		m.showError(fmt.Sprintf("Kontener %s działa. Zatrzymaj go (s), żeby go usunąć.", c.Name))
	default:
		m.askContainer(c, "Usunąć", "usuwanie…", "usunąć", m.source.Remove)
	}
}

func (m *Model) askContainer(c docker.Container, question, label, verb string, run func(context.Context, string) error) {
	m.ask(operation{
		section:  sectionContainers,
		id:       c.ID,
		question: fmt.Sprintf("%s kontener %s?", question, c.Name),
		label:    label,
		failure:  fmt.Sprintf("Nie udało się %s kontenera %s", verb, c.Name),
		run:      func(ctx context.Context) error { return run(ctx, c.ID) },
	})
}

// askRemoveImage pyta o usunięcie zaznaczonego obrazu.
func (m *Model) askRemoveImage() {
	img, ok := m.images.selected()
	if !ok {
		return
	}
	names := 0
	for _, other := range m.images.items {
		if other.ID == img.ID {
			names++
		}
	}

	name := imageName(img)
	question := fmt.Sprintf("Usunąć obraz %s?", name)
	if names > 1 {
		question = fmt.Sprintf("Usunąć nazwę %s? Sam obraz zostanie, bo ma jeszcze inne nazwy.", name)
	} else if img.Containers > 0 {
		// Docker i tak by odmówił.
		m.showError(fmt.Sprintf("Obrazu %s używają kontenery (%d). Najpierw trzeba je usunąć.", name, img.Containers))
		return
	}
	m.ask(operation{
		section:  sectionImages,
		id:       imageKey(img),
		question: question,
		label:    "usuwanie…",
		failure:  "Nie udało się usunąć obrazu " + name,
		run:      func(ctx context.Context) error { return m.source.RemoveImage(ctx, img.Ref()) },
	})
}

// askToggleProject pyta o zatrzymanie projektu, w którym coś działa, albo
// o uruchomienie zatrzymanego.
func (m *Model) askToggleProject() {
	p, ok := m.projects.selected()
	switch {
	case !ok:
	case p.Active > 0:
		m.askProject(p, fmt.Sprintf("Zatrzymać projekt %s?", p.Name), "zatrzymywanie…", "zatrzymać", m.source.StopProject)
	default:
		m.askProject(p, fmt.Sprintf("Uruchomić projekt %s?", p.Name), "uruchamianie…", "uruchomić", m.source.StartProject)
	}
}

func (m *Model) askRestartProject() {
	if p, ok := m.projects.selected(); ok {
		m.askProject(p, fmt.Sprintf("Zrestartować projekt %s?", p.Name), "restartowanie…", "zrestartować", m.source.RestartProject)
	}
}

func (m *Model) askDownProject() {
	if p, ok := m.projects.selected(); ok {
		question := fmt.Sprintf("Wykonać down projektu %s? Jego kontenery (%d) i sieci zostaną usunięte, wolumeny zostaną.", p.Name, p.Containers)
		m.askProject(p, question, "usuwanie…", "usunąć", m.source.DownProject)
	}
}

// askResetProject pyta o down i up projektu. Bez plików compose nie dałoby się
// go odtworzyć, więc ich brak zgłasza od razu.
func (m *Model) askResetProject() {
	p, ok := m.projects.selected()
	if !ok || m.actions[projectKey(p)] != nil {
		return
	}
	if _, err := composeFiles(p.ConfigFiles); err != nil {
		m.showError(fmt.Sprintf("Projekt %s: %v", p.Name, err))
		return
	}
	m.ask(operation{
		section:  sectionCompose,
		id:       projectKey(p),
		question: fmt.Sprintf("Wykonać down i up projektu %s? Jego kontenery (%d) i sieci zostaną usunięte i utworzone od nowa, wolumeny zostaną.", p.Name, p.Containers),
		label:    "resetowanie…",
		failure:  "Nie udało się zresetować projektu " + p.Name,
		timeout:  applyTimeout,
		run:      func(ctx context.Context) error { return m.source.ResetProject(ctx, p) },
	})
}

func (m *Model) askProject(p docker.Project, question, label, verb string, run func(context.Context, string) error) {
	m.ask(operation{
		section:  sectionCompose,
		id:       projectKey(p),
		question: question,
		label:    label,
		failure:  fmt.Sprintf("Nie udało się %s projektu %s", verb, p.Name),
		run:      func(ctx context.Context) error { return run(ctx, p.Name) },
	})
}

// applyProject wdraża zmieniony plik compose. Nie pyta o zgodę, bo zapis pliku
// jest właśnie poleceniem wdrożenia.
func (m *Model) applyProject(p docker.Project) tea.Cmd {
	return m.startAction(operation{
		section: sectionCompose,
		id:      projectKey(p),
		label:   "wdrażanie…",
		failure: "Nie udało się wdrożyć zmian w projekcie " + p.Name,
		timeout: applyTimeout,
		run:     func(ctx context.Context) error { return m.source.ApplyProject(ctx, p) },
	})
}

// ask otwiera pytanie o operację. Dotyczy ona wybranego elementu nawet wtedy,
// gdy lista pod pytaniem się zmieni.
func (m *Model) ask(op operation) {
	if m.actions[op.id] != nil {
		return
	}
	m.confirm = &confirmDialog{
		question: op.question,
		accept:   func(m *Model) tea.Cmd { return m.startAction(op) },
		keys:     newConfirmKeyMap(),
	}
	m.layout()
}

// startAction uruchamia operację w tle, chyba że na tym elemencie trwa już inna.
func (m *Model) startAction(op operation) tea.Cmd {
	if m.actions[op.id] != nil {
		return nil
	}
	m.actions[op.id] = &action{section: op.section, label: op.label}
	m.list(op.section).updateRows()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), cmp.Or(op.timeout, actionTimeout))
		defer cancel()
		err := op.run(ctx)
		if err != nil {
			err = fmt.Errorf("%s: %w", op.failure, err)
		}
		return actionMsg{id: op.id, info: op.success, err: err}
	}
}

// finishAction odnotowuje wynik i pobiera listę. Do nadejścia świeżej listy
// operacja zostaje na ekranie, bo stare dane byłyby mylące.
func (m *Model) finishAction(msg actionMsg) tea.Cmd {
	if msg.err != nil {
		m.showError(msg.err.Error())
	} else if msg.info != "" {
		m.showInfo(msg.info)
	}
	a := m.actions[msg.id]
	if a == nil {
		return nil
	}
	a.done = true
	if cmd := m.refreshSection(a.section); cmd != nil {
		return cmd
	}
	m.refetch[a.section] = true
	return nil
}

// listArrived kończy operacje, których wynik widać już na nowej liście.
func (m *Model) listArrived(s section) tea.Cmd {
	if m.refetch[s] {
		// Ta odpowiedź mogła powstać przed końcem operacji.
		delete(m.refetch, s)
		return m.refreshSection(s)
	}
	for id, a := range m.actions {
		if a.done && a.section == s {
			delete(m.actions, id)
		}
	}
	m.list(s).updateRows()
	return nil
}
