package tui

import (
	"context"
	"fmt"
	"os"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

// section to jedna z list, między którymi przełącza menu pod Tab.
type section int

const (
	sectionContainers section = iota
	sectionImages
	sectionCompose
	sectionVolumes
	sectionNetworks
)

// sectionNames ustala też kolejność w menu.
var sectionNames = []string{
	sectionContainers: "Kontenery",
	sectionImages:     "Obrazy",
	sectionCompose:    "Docker Compose",
	sectionVolumes:    "Wolumeny",
	sectionNetworks:   "Sieci",
}

// sectionList to część listy niezależna od typu elementów.
type sectionList interface {
	setSize(width, height int)
	handleKey(msg tea.KeyPressMsg) tea.Cmd
	content(width int) string
	updateRows()
	selectRow(line int) bool
}

type (
	// containersMsg, imagesMsg i projectsMsg niosą wyniki pobrania list.
	containersMsg struct {
		containers []docker.Container
		err        error
	}
	imagesMsg struct {
		images []docker.Image
		err    error
	}
	projectsMsg struct {
		projects []docker.Project
		err      error
	}
)

func newContainerList(keys table.KeyMap, actions map[string]*action, usage map[string]docker.Usage) list[docker.Container] {
	return newList("kontenerów", keys,
		[]column{
			{title: "NAZWA", weight: 3},
			{title: "OBRAZ", weight: 3},
			{title: "STATUS", weight: 4},
			{title: "CPU", fixed: 6},
			{title: "PAMIĘĆ", fixed: 6},
			{title: "PORTY", weight: 3},
			{title: "ID", fixed: 12, minWidth: 100}, // jest też w opisie
		},
		func(c docker.Container) string { return c.ID },
		func(c docker.Container) table.Row {
			status := c.Status
			if a := actions[c.ID]; a != nil {
				status = a.label // operacja w toku zastępuje status
			}
			cpu, memory := usageCells(c, usage)
			return table.Row{c.Name, c.Image, status, cpu, memory, c.Ports, shortID(c.ID)}
		},
	)
}

func newImageList(keys table.KeyMap, actions map[string]*action) list[docker.Image] {
	return newList("obrazów", keys,
		[]column{
			{title: "REPOZYTORIUM", weight: 3},
			{title: "TAG", weight: 2},
			{title: "UŻYWANY", fixed: 9},
			{title: "ROZMIAR", fixed: 8},
			{title: "UTWORZONY", fixed: 10},
			{title: "ID", fixed: 12},
		},
		imageKey,
		func(i docker.Image) table.Row {
			used := "nie"
			if i.Containers > 0 {
				used = fmt.Sprintf("tak (%d)", i.Containers)
			}
			if a := actions[imageKey(i)]; a != nil {
				used = a.label
			}
			created := ""
			if !i.Created.IsZero() {
				created = i.Created.Local().Format("2006-01-02")
			}
			return table.Row{i.Repository, i.Tag, used, formatSize(i.Size), created, shortID(i.ID)}
		},
	)
}

// imageKey rozróżnia też nazwy tego samego obrazu.
func imageKey(i docker.Image) string {
	return i.ID + " " + i.Repository + ":" + i.Tag
}

func newProjectList(keys table.KeyMap, actions map[string]*action) list[docker.Project] {
	return newList("projektów Compose", keys,
		[]column{
			{title: "PROJEKT", weight: 3},
			{title: "STATUS", fixed: 15},
			{title: "USŁUGI", weight: 3},
			{title: "PLIK", weight: 5},
		},
		projectKey,
		func(p docker.Project) table.Row {
			status := projectStatus(p.Active, p.Containers)
			if a := actions[projectKey(p)]; a != nil {
				status = a.label
			}
			return table.Row{p.Name, status, strings.Join(p.Services, ", "), shortenHome(p.ConfigFiles)}
		},
	)
}

// projectKey nie może się pomylić z ID kontenera ani obrazu.
func projectKey(p docker.Project) string { return "compose:" + p.Name }

// shortenHome skraca ścieżki w katalogu domowym do ~.
func shortenHome(paths string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "/" || home == "" {
		return paths
	}
	parts := strings.Split(paths, ",")
	for i, p := range parts {
		if rest, ok := strings.CutPrefix(p, home+"/"); ok {
			parts[i] = "~/" + rest
		}
	}
	return strings.Join(parts, ", ")
}

func (m *Model) list(s section) sectionList {
	switch s {
	case sectionImages:
		return &m.images
	case sectionCompose:
		return &m.projects
	case sectionVolumes:
		return &m.volumes
	case sectionNetworks:
		return &m.networks
	default:
		return &m.containers
	}
}

// currentList zwraca listę widoczną na ekranie.
func (m *Model) currentList() sectionList { return m.list(m.section) }

// showSection przełącza listę i od razu ją odświeża.
func (m *Model) showSection(s section) tea.Cmd {
	m.section = s
	m.showProject("")
	return m.refresh()
}

// openProjectContainers pokazuje listę kontenerów zawężoną do zaznaczonego projektu.
func (m *Model) openProjectContainers() tea.Cmd {
	p, ok := m.projects.selected()
	if !ok {
		return nil
	}
	m.section = sectionContainers
	m.showProject(p.Name)
	m.containers.table.GotoTop()
	return m.refresh()
}

// showProject zawęża listę kontenerów do projektu; pusta nazwa pokazuje wszystkie.
func (m *Model) showProject(name string) {
	m.project = name
	m.containers.replace(m.visibleContainers())
	m.layout()
}

func (m *Model) visibleContainers() []docker.Container {
	if m.project == "" {
		return m.allContainers
	}
	var out []docker.Container
	for _, c := range m.allContainers {
		if c.Project == m.project {
			out = append(out, c)
		}
	}
	return out
}

// refresh pobiera widoczną listę.
func (m *Model) refresh() tea.Cmd { return m.refreshSection(m.section) }

// refreshSection pobiera listę albo zwraca nil, gdy zapytanie już trwa.
func (m *Model) refreshSection(s section) tea.Cmd {
	switch s {
	case sectionImages:
		return m.images.refresh(m.fetchImages())
	case sectionCompose:
		return m.projects.refresh(m.fetchProjects())
	case sectionVolumes:
		return m.volumes.refresh(m.fetchVolumes())
	case sectionNetworks:
		return m.networks.refresh(m.fetchNetworks())
	default:
		return m.containers.refresh(m.fetchContainers())
	}
}

func (m Model) fetchContainers() tea.Cmd {
	return fetch(m.source.Containers, func(items []docker.Container, err error) tea.Msg {
		return containersMsg{containers: items, err: err}
	})
}

func (m Model) fetchImages() tea.Cmd {
	return fetch(m.source.Images, func(items []docker.Image, err error) tea.Msg {
		return imagesMsg{images: items, err: err}
	})
}

func (m Model) fetchProjects() tea.Cmd {
	return fetch(m.source.Projects, func(items []docker.Project, err error) tea.Msg {
		return projectsMsg{projects: items, err: err}
	})
}

// fetch zamienia zapytanie o listę na polecenie z limitem czasu.
func fetch[T any](get func(context.Context) ([]T, error), msg func([]T, error) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		return msg(get(ctx))
	}
}

func (m Model) sectionTitle() string {
	if m.actions[pruneID] != nil {
		return " · usuwanie nieużywanych obrazów…"
	}
	switch m.section {
	case sectionImages:
		return m.images.title("obrazy")
	case sectionCompose:
		return m.projects.title("projekty Compose")
	case sectionVolumes:
		return m.volumes.title("wolumeny")
	case sectionNetworks:
		return m.networks.title("sieci")
	}
	title := m.containers.title("kontenery")
	if m.project != "" {
		title = " · projekt " + m.project + title
	}
	if !m.containers.ready() {
		return title
	}
	active := 0
	for _, c := range m.containers.items {
		if c.Active {
			active++
		}
	}
	return title + fmt.Sprintf(", działające: %d", active)
}

func (m Model) sectionKeys() help.KeyMap {
	switch m.section {
	case sectionImages:
		return newImagesKeyMap(m.keys)
	case sectionCompose:
		return newComposeKeyMap(m.keys)
	case sectionVolumes:
		return volumesKeyMap{m.keys}
	case sectionNetworks:
		return newNetworksKeyMap(m.keys)
	}
	if m.project != "" {
		return projectContainersKeyMap{m.keys}
	}
	return m.keys
}
