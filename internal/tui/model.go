// Package tui zawiera interfejs terminalowy aplikacji.
package tui

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"doki/internal/docker"
)

const (
	appName         = "doki"
	refreshInterval = 2 * time.Second
	requestTimeout  = 5 * time.Second
)

// Source dostarcza dane o kontenerach.
type Source interface {
	Containers(ctx context.Context) ([]docker.Container, error)
	Images(ctx context.Context) ([]docker.Image, error)
	Projects(ctx context.Context) ([]docker.Project, error)
	Volumes(ctx context.Context) ([]docker.Volume, error)
	DescribeVolume(ctx context.Context, name string) (docker.VolumeDetails, error)
	VolumeSize(ctx context.Context, name string) (int64, error)
	Networks(ctx context.Context) ([]docker.NetworkInfo, error)
	DescribeNetwork(ctx context.Context, id string) (docker.NetworkDetails, error)
	Describe(ctx context.Context, id string) (docker.Details, error)
	Stats(ctx context.Context, id string) (docker.Stats, error)
	Usage(ctx context.Context, ids []string) map[string]docker.Usage
	// ShellCommand zwraca polecenie otwierające terminal w kontenerze.
	ShellCommand(id, name string) *exec.Cmd
	// DescribeProject i ProjectStats dotyczą kontenerów projektu Compose.
	DescribeProject(ctx context.Context, name string) ([]docker.Details, error)
	ProjectStats(ctx context.Context, name string) (map[string]docker.Stats, error)
	Start(ctx context.Context, id string) error
	Stop(ctx context.Context, id string) error
	Restart(ctx context.Context, id string) error
	Remove(ctx context.Context, id string) error
	RemoveImage(ctx context.Context, ref string) error
	RemoveVolume(ctx context.Context, name string) error
	RemoveNetwork(ctx context.Context, id string) error
	CreateNetwork(ctx context.Context, n docker.NewNetwork) (string, error)
	// CreateContainer tworzy i od razu uruchamia kontener.
	CreateContainer(ctx context.Context, n docker.NewContainer) (string, error)
	StartProject(ctx context.Context, name string) error
	StopProject(ctx context.Context, name string) error
	RestartProject(ctx context.Context, name string) error
	DownProject(ctx context.Context, name string) error
	ApplyProject(ctx context.Context, p docker.Project) error
	ResetProject(ctx context.Context, p docker.Project) error
	// FollowLogs wysyła linie logów do lines, aż strumień się skończy
	// lub ctx zostanie anulowany.
	FollowLogs(ctx context.Context, id string, tail int, lines chan<- docker.LogLine) error
	// FollowProjectLogs robi to samo dla wszystkich kontenerów projektu Compose,
	// a tail dotyczy każdego z osobna.
	FollowProjectLogs(ctx context.Context, name string, tail int, lines chan<- docker.LogLine) error
}

// tickMsg uruchamia okresowe odświeżenie.
type tickMsg struct{}

// Model jest głównym modelem aplikacji.
type Model struct {
	source        Source
	keys          keyMap
	help          help.Model
	section       section
	containers    list[docker.Container]
	allContainers []docker.Container // lista przed zawężeniem do projektu
	project       string             // projekt, do którego zawężono kontenery; pusty: wszystkie
	images        list[docker.Image]
	projects      list[docker.Project]
	volumes       list[docker.Volume]
	networks      list[docker.NetworkInfo]
	view          view                    // nil, gdy widać listę
	menu          *sectionMenu            // nil, gdy menu jest zamknięte
	confirm       *confirmDialog          // nil, gdy nie ma otwartego pytania
	form          *networkForm            // nil, gdy formularz jest zamknięty
	create        *containerForm          // nil, gdy formularz kontenera jest zamknięty
	refetch       map[section]bool        // listy, które po bieżącym zapytaniu trzeba pobrać ponownie
	actions       map[string]*action      // operacje w toku, według identyfikatora z listy
	usage         map[string]docker.Usage // zużycie zasobów według ID kontenera
	measuring     bool                    // pomiar zużycia jest w toku
	notices       []notice                // wiadomości do pokazania w okienku, po kolei
	lastClick     time.Time
	version       string // pokazywana w nagłówku
	width         int
	height        int
}

// New tworzy model w stanie początkowym.
func New(source Source) Model {
	keys := newKeyMap()
	actions := map[string]*action{}
	usage := map[string]docker.Usage{}
	m := Model{
		source:     source,
		keys:       keys,
		help:       help.New(),
		containers: newContainerList(keys.Table, actions, usage),
		images:     newImageList(keys.Table, actions),
		projects:   newProjectList(keys.Table, actions),
		volumes:    newVolumeList(keys.Table, actions),
		networks:   newNetworkList(keys.Table, actions),
		actions:    actions,
		usage:      usage,
		refetch:    map[section]bool{},
	}
	m.help.ShortSeparator = "  " // węższy od domyślnego, żeby skróty mieściły się w 80 kolumnach
	m.containers.fetching = true // Init od razu wysyła zapytanie
	return m
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.fetchContainers(), tick())
}

func tick() tea.Cmd {
	return tea.Tick(refreshInterval, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()

	case tickMsg:
		return m, tea.Batch(m.refresh(), tick())

	case containersMsg:
		if msg.err == nil {
			m.allContainers = msg.containers
		}
		m.containers.set(m.visibleContainers(), msg.err)
		return m, tea.Batch(m.listArrived(sectionContainers), m.fetchUsage())

	case usageMsg:
		m.handleUsage(msg)

	case imagesMsg:
		m.images.set(msg.images, msg.err)
		return m, m.listArrived(sectionImages)

	case projectsMsg:
		m.projects.set(msg.projects, msg.err)
		return m, m.listArrived(sectionCompose)

	case volumesMsg:
		m.volumes.set(msg.volumes, msg.err)
		return m, m.listArrived(sectionVolumes)

	case networksMsg:
		m.networks.set(msg.networks, msg.err)
		if m.create != nil {
			if msg.err == nil {
				m.create.setNetworks(msg.networks)
			} else {
				m.create.err = fmt.Errorf("Nie udało się pobrać listy sieci: %w", msg.err)
			}
		}
		return m, m.listArrived(sectionNetworks)

	case networkCreatedMsg:
		return m, m.handleNetworkCreated(msg)

	case containerCreatedMsg:
		return m, m.handleContainerCreated(msg)

	case tea.PasteMsg:
		if m.create != nil && len(m.notices) == 0 {
			return m, m.create.updateInput(msg)
		}
		if m.form != nil && len(m.notices) == 0 {
			return m, m.form.updateInput(msg)
		}

	case networkMsg:
		if m.view == msg.view {
			return m, msg.view.handleDetails(msg)
		}

	case actionMsg:
		return m, m.finishAction(msg)

	case shellMsg:
		if msg.err != nil {
			m.showError("Terminal kontenera " + msg.name + ": " + msg.err.Error())
		}
		return m, m.refresh()

	case pruneMsg:
		m.askPrune(msg)

	case editorMsg:
		return m, m.handleEditor(msg)

	case logsMsg:
		if logs, ok := m.view.(*logsView); ok && logs.stream == msg.stream {
			return m, logs.handleLogs(msg)
		}

	case detailsMsg:
		if m.view == msg.view {
			return m, msg.view.handleDetails(msg)
		}

	case volumeMsg:
		if m.view == msg.view {
			return m, msg.view.handleDetails(msg)
		}

	case volumeSizeMsg:
		if m.view == msg.view {
			msg.view.handleSize(msg)
		}

	case projectMsg:
		if m.view == msg.view {
			return m, msg.view.handleContainers(msg)
		}

	case projectStatsMsg:
		if m.view == msg.view {
			return m, msg.view.handleStats(msg)
		}

	case statsMsg:
		if m.view == msg.view {
			return m, msg.view.handleStats(msg)
		}

	case tea.MouseClickMsg:
		return m.handleClick(msg)

	case tea.MouseWheelMsg:
		return m, m.handleWheel(msg)

	case tea.KeyPressMsg:
		if len(m.notices) > 0 {
			return m, m.handleNoticeKey(msg)
		}
		if m.confirm != nil {
			return m, m.handleConfirmKey(msg)
		}
		if m.menu != nil {
			return m, m.handleMenuKey(msg)
		}
		if m.form != nil {
			return m, m.handleFormKey(msg)
		}
		if m.create != nil {
			return m, m.handleContainerFormKey(msg)
		}
		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit
		case key.Matches(msg, m.keys.Help):
			m.help.ShowAll = !m.help.ShowAll
			m.layout()
		case m.view != nil:
			if key.Matches(msg, m.keys.Back) {
				m.closeView()
				return m, nil
			}
			return m, m.view.handleKey(msg)
		case key.Matches(msg, m.keys.Menu):
			m.openMenu()
		// Na liście projektów ten sam skrót to reset; lista i tak odświeża się sama.
		case m.section != sectionCompose && key.Matches(msg, m.keys.Refresh):
			return m, m.refresh()
		case m.section == sectionImages && key.Matches(msg, m.keys.Create):
			return m, m.openContainerForm()
		case m.section == sectionImages && key.Matches(msg, m.keys.Prune):
			return m, m.findUnusedImages()
		case m.section == sectionImages && key.Matches(msg, m.keys.Delete):
			m.askRemoveImage()
		case m.section == sectionCompose:
			return m, m.handleComposeKey(msg)
		case m.section == sectionVolumes:
			return m, m.handleVolumesKey(msg)
		case m.section == sectionNetworks:
			return m, m.handleNetworksKey(msg)
		case m.project != "" && key.Matches(msg, m.keys.Back):
			return m, m.showSection(sectionCompose)
		case m.section != sectionContainers:
			return m, m.currentList().handleKey(msg)
		case key.Matches(msg, m.keys.Details):
			return m, m.openDetails()
		case key.Matches(msg, m.keys.Logs):
			return m, m.openLogs()
		case key.Matches(msg, m.keys.Shell):
			return m, m.openShell()
		case key.Matches(msg, m.keys.Toggle):
			m.askToggle()
		case key.Matches(msg, m.keys.Restart):
			m.askRestart()
		case key.Matches(msg, m.keys.Delete):
			m.askRemoveContainer()
		default:
			return m, m.currentList().handleKey(msg)
		}
	}
	return m, nil
}

// openLogs otwiera logi zaznaczonego kontenera.
func (m *Model) openLogs() tea.Cmd {
	c, ok := m.containers.selected()
	if !ok {
		return nil
	}
	logs := newLogsView(c.Name, openLogStream(m.source.FollowLogs, c.ID), newLogsKeyMap(m.keys))
	m.openView(logs)
	return logs.stream.next()
}

// openDetails otwiera opis zaznaczonego kontenera.
func (m *Model) openDetails() tea.Cmd {
	c, ok := m.containers.selected()
	if !ok {
		return nil
	}
	details := newDetailsView(m.source, c, newDetailsKeyMap(m.keys))
	m.openView(details)
	return tea.Batch(details.fetchDetails(0), details.fetchStats(0))
}

// layout dopasowuje komponenty do rozmiaru okna.
func (m *Model) layout() {
	m.help.SetWidth(max(0, m.width-footerStyle.GetHorizontalFrameSize()))
	width, height := m.contentSize()
	m.containers.setSize(width, height)
	m.images.setSize(width, height)
	m.projects.setSize(width, height)
	m.volumes.setSize(width, height)
	m.networks.setSize(width, height)
	if m.create != nil {
		m.create.setSize(m.width, m.height)
	}
	if m.view != nil {
		m.view.setSize(width, height)
	}
}

// contentSize zwraca miejsce wewnątrz ramki.
func (m Model) contentSize() (width, height int) {
	width = m.width - bodyStyle.GetHorizontalFrameSize()
	height = m.height - lipgloss.Height(m.header()) - lipgloss.Height(m.footer()) - bodyStyle.GetVerticalFrameSize()
	return max(0, width), max(0, height)
}

func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = appName
	return v
}

// render zwraca cały ekran razem z otwartym okienkiem.
func (m Model) render() string {
	screen := m.screen()
	if p := m.popup(); p != nil && screen != "" {
		return placeOver(screen, p.box(m.width, m.height), m.width, m.height)
	}
	return screen
}

// screen składa ekran: nagłówek, treść wypełniająca resztę okna i stopka.
func (m Model) screen() string {
	// Rozmiar okna przychodzi dopiero w pierwszym WindowSizeMsg.
	if m.width == 0 || m.height == 0 {
		return ""
	}

	width, height := m.contentSize()
	if width == 0 || height == 0 {
		return lipgloss.JoinVertical(lipgloss.Left, m.header(), m.footer())
	}
	content := lipgloss.NewStyle().MaxWidth(width).MaxHeight(height).Render(m.content(width))
	body := bodyStyle.
		Width(m.width).
		Height(height + bodyStyle.GetVerticalFrameSize()).
		Render(content)

	return lipgloss.JoinVertical(lipgloss.Left, m.header(), m.withBadge(body), m.footer())
}

// withBadge wstawia nazwę widoku w lewy dolny róg ramki. W stopce nie ma na nią
// miejsca, bo w wąskim oknie zajmują ją skróty.
func (m Model) withBadge(body string) string {
	name := sectionNames[m.section]
	if m.view != nil {
		name = m.view.name()
	}
	badge := badgeStyle.Render(strings.ToUpper(name))
	end := 1 + lipgloss.Width(badge) // pierwsza kolumna to róg ramki
	if end > m.width-1 {
		return body
	}
	i := strings.LastIndex(body, "\n") + 1
	border := body[i:]
	return body[:i] + ansi.Cut(border, 0, 1) + badge + ansi.Cut(border, end, m.width)
}

// WithVersion ustawia wersję programu pokazywaną w nagłówku.
func (m Model) WithVersion(version string) Model {
	if version != "" && version[0] >= '0' && version[0] <= '9' {
		version = "v" + version
	}
	m.version = version
	return m
}

func (m Model) header() string {
	title := appName
	if m.view != nil {
		title += m.view.title()
	} else {
		title += m.sectionTitle()
	}
	// Wersja stoi po prawej, a gdy brakuje miejsca, ustępuje tytułowi.
	room := m.width - headerStyle.GetHorizontalFrameSize() - lipgloss.Width(title) - lipgloss.Width(m.version)
	if m.version != "" && room >= 2 {
		title += strings.Repeat(" ", room) + m.version
	}
	return headerStyle.Width(m.width).MaxHeight(1).Render(title)
}

func (m Model) footer() string {
	keys := m.sectionKeys()
	if len(m.notices) > 0 {
		keys = newNoticeKeyMap()
	} else if m.view != nil {
		keys = m.view.helpKeys()
	} else if m.confirm != nil {
		keys = m.confirm.keys
	} else if m.menu != nil {
		keys = m.menu.keys
	} else if m.form != nil {
		keys = m.form.keys
	} else if m.create != nil {
		keys = m.create.helpKeys()
	}
	return footerStyle.Render(m.help.View(keys))
}

func (m Model) content(width int) string {
	if m.view != nil {
		return m.view.content(width)
	}
	return m.currentList().content(width)
}
