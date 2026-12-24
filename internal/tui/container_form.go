package tui

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"doki/internal/docker"
)

const (
	defaultNetwork = "bridge"
	// envMaxHeight to wysokość pola zmiennych; w niskim oknie jest mniejsza.
	envMaxHeight = 5
	// containerFormExtra to linie okienka poza polem zmiennych, razem z ramką,
	// marginesem i miejscem na krótki błąd.
	containerFormExtra = 14
)

// Pola formularza kontenera w kolejności na ekranie.
const (
	containerFieldName = iota
	containerFieldEnv
	containerFieldNetwork
	containerFieldCount
)

// containerForm to okienko tworzenia kontenera z obrazu.
type containerForm struct {
	image    docker.Image
	name     textinput.Model
	env      textarea.Model
	networks []string // nazwy do wyboru
	network  string
	focus    int
	err      error
	busy     bool // Docker tworzy kontener
	keys     containerFormKeyMap
}

// containerCreatedMsg niesie wynik utworzenia kontenera z formularza form.
type containerCreatedMsg struct {
	form *containerForm
	id   string
	err  error
}

// openContainerForm otwiera formularz dla zaznaczonego obrazu i pobiera sieci,
// bo ich lista mogła jeszcze nie być otwierana.
func (m *Model) openContainerForm() tea.Cmd {
	img, ok := m.images.selected()
	if !ok {
		return nil
	}
	f := &containerForm{image: img, name: textinput.New(), env: textarea.New(), network: defaultNetwork, keys: newContainerFormKeyMap()}

	f.name.Prompt = ""
	f.name.Placeholder = "puste: Docker wybierze sam"
	f.name.CharLimit = 128
	nameStyles := f.name.Styles()
	nameStyles.Cursor.Blink = false
	f.name.SetStyles(nameStyles)

	f.env.Prompt = ""
	f.env.ShowLineNumbers = false
	f.env.Placeholder = "NAZWA=wartość, każda w osobnej linii"
	f.env.MaxHeight = 0 // dowolnie wiele zmiennych
	envStyles := f.env.Styles()
	envStyles.Cursor.Blink = false
	envStyles.Focused.CursorLine = lipgloss.NewStyle()
	f.env.SetStyles(envStyles)

	f.setNetworks(m.networks.items)
	f.setFocus(containerFieldName)
	m.create = f
	m.layout()
	return m.refreshSection(sectionNetworks)
}

func (m *Model) closeContainerForm() {
	m.create = nil
	m.layout()
}

func (f *containerForm) setNetworks(networks []docker.NetworkInfo) {
	f.networks = nil
	for _, n := range networks {
		f.networks = append(f.networks, n.Name)
	}
	if !slices.Contains(f.networks, f.network) {
		// Wybrana sieć mogła zniknąć.
		f.network = defaultNetwork
		if !slices.Contains(f.networks, defaultNetwork) {
			f.networks = append([]string{defaultNetwork}, f.networks...)
		}
	}
}

func (f *containerForm) moveNetwork(step int) {
	i := slices.Index(f.networks, f.network) + step
	f.network = f.networks[(i+len(f.networks))%len(f.networks)]
	f.err = nil
}

func (f *containerForm) setFocus(field int) {
	f.focus = (field + containerFieldCount) % containerFieldCount
	f.name.Blur()
	f.env.Blur()
	switch f.focus {
	case containerFieldName:
		f.name.Focus()
	case containerFieldEnv:
		f.env.Focus()
	}
}

func (f *containerForm) setSize(width, height int) {
	inner := f.innerWidth(width)
	f.name.SetWidth(max(1, inner-formLabelWidth-3))
	f.env.SetWidth(max(1, inner-formLabelWidth-2))
	f.env.SetHeight(max(1, min(envMaxHeight, height-containerFormExtra)))
}

func (f *containerForm) innerWidth(width int) int {
	return max(1, min(formWidth, width)-dialogStyle.GetHorizontalFrameSize())
}

// handleContainerFormKey obsługuje klawisze otwartego formularza. Litery trafiają
// do pól, więc zwykłe skróty aplikacji są wtedy wyłączone.
func (m *Model) handleContainerFormKey(msg tea.KeyPressMsg) tea.Cmd {
	f := m.create
	switch {
	case key.Matches(msg, f.keys.Quit):
		return tea.Quit
	case key.Matches(msg, f.keys.Cancel):
		m.closeContainerForm()
	case f.busy:
	case key.Matches(msg, f.keys.Next):
		f.setFocus(f.focus + 1)
	case key.Matches(msg, f.keys.Prev):
		f.setFocus(f.focus - 1)
	case f.focus == containerFieldEnv:
		// Strzałki chodzą po liniach, a z krawędzi pola przechodzą dalej.
		info := f.env.LineInfo()
		switch {
		case msg.Code == tea.KeyUp && f.env.Line() == 0 && info.RowOffset == 0:
			f.setFocus(f.focus - 1)
		case msg.Code == tea.KeyDown && f.env.Line() == f.env.LineCount()-1 && info.RowOffset >= info.Height-1:
			f.setFocus(f.focus + 1)
		default:
			return f.updateInput(msg)
		}
	case msg.Code == tea.KeyUp:
		f.setFocus(f.focus - 1)
	case msg.Code == tea.KeyDown:
		f.setFocus(f.focus + 1)
	case key.Matches(msg, f.keys.Submit):
		return m.submitContainer()
	case f.focus == containerFieldNetwork:
		switch msg.Code {
		case tea.KeyLeft:
			f.moveNetwork(-1)
		case tea.KeyRight, tea.KeySpace:
			f.moveNetwork(1)
		}
	default:
		return f.updateInput(msg)
	}
	return nil
}

// updateInput przekazuje wpisany lub wklejony tekst do aktywnego pola.
func (f *containerForm) updateInput(msg tea.Msg) tea.Cmd {
	if f.busy {
		return nil
	}
	var cmd tea.Cmd
	switch f.focus {
	case containerFieldName:
		f.name, cmd = f.name.Update(msg)
	case containerFieldEnv:
		f.env, cmd = f.env.Update(msg)
	default:
		return nil
	}
	f.err = nil
	return cmd
}

func (m *Model) submitContainer() tea.Cmd {
	f, source := m.create, m.source
	n, field, err := f.parse()
	if err != nil {
		f.err = err
		f.setFocus(field)
		return nil
	}
	f.err, f.busy = nil, true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		id, err := source.CreateContainer(ctx, n)
		return containerCreatedMsg{form: f, id: id, err: err}
	}
}

// containerNamePattern to reguła samego Dockera.
var containerNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]+$`)

// parse sprawdza pola. Przy błędzie zwraca też pole, którego dotyczy.
func (f *containerForm) parse() (docker.NewContainer, int, error) {
	n := docker.NewContainer{Image: f.image.Ref(), Name: strings.TrimSpace(f.name.Value()), Network: f.network}
	if n.Name != "" && !containerNamePattern.MatchString(n.Name) {
		return n, containerFieldName, errors.New("Nazwa musi mieć co najmniej 2 znaki: litery bez polskich znaków, cyfry oraz _ . - i zaczynać się literą lub cyfrą.")
	}
	env, err := parseEnv(f.env.Value())
	if err != nil {
		return n, containerFieldEnv, err
	}
	n.Env = env
	return n, 0, nil
}

// parseEnv czyta zmienne tak jak docker run --env-file: pomija puste linie
// i komentarze, a cudzysłowy zostawia w wartości.
func parseEnv(text string) ([]string, error) {
	var out []string
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimLeft(strings.TrimSuffix(line, "\r"), " \t")
		if strings.TrimSpace(line) == "" || line[0] == '#' {
			continue
		}
		name, _, ok := strings.Cut(line, "=")
		if !ok || name == "" || strings.ContainsAny(name, " \t") {
			return nil, fmt.Errorf("Zmienna w linii %d musi mieć postać NAZWA=wartość.", i+1)
		}
		out = append(out, line)
	}
	return out, nil
}

// handleContainerCreated po powodzeniu pokazuje nowy kontener na liście.
func (m *Model) handleContainerCreated(msg containerCreatedMsg) tea.Cmd {
	open := m.create == msg.form
	if msg.err != nil {
		if open {
			m.create.busy, m.create.err = false, msg.err
		} else {
			m.showError(fmt.Sprintf("Nie udało się utworzyć kontenera z obrazu %s: %v", imageName(msg.form.image), msg.err))
		}
		return nil
	}
	m.containers.selectNext = msg.id
	var cmd tea.Cmd
	if open {
		m.closeContainerForm()
		cmd = m.showSection(sectionContainers)
	} else {
		// Użytkownik zajął się już czymś innym, więc zostaje tam, gdzie jest.
		cmd = m.refreshSection(sectionContainers)
	}
	if cmd == nil {
		m.refetch[sectionContainers] = true
	}
	return cmd
}

// Linie treści formularza, w które można kliknąć; muszą się zgadzać z box.
const (
	containerNameLine = 2
	containerEnvLine  = 4
)

func (f *containerForm) networkLine() int { return containerEnvLine + f.env.Height() + 1 }
func (f *containerForm) submitLine() int  { return f.networkLine() + 2 }

func (f *containerForm) box(width, _ int) string {
	inner := f.innerWidth(width)
	label := func(field int, text string) string {
		marker, labels := "  ", labelStyle
		if field == f.focus {
			marker, labels = "› ", sectionStyle
		}
		return labels.Render(marker) + labels.Width(formLabelWidth).Render(text)
	}
	indent := strings.Repeat(" ", formLabelWidth+2)

	lines := []string{
		sectionStyle.Render(ansi.Truncate("Nowy kontener z "+imageName(f.image), inner, "…")),
		"",
		label(containerFieldName, "Nazwa") + f.name.View(),
		"",
	}
	for i, line := range strings.Split(f.env.View(), "\n") {
		if i == 0 {
			lines = append(lines, label(containerFieldEnv, "Zmienne")+line)
		} else {
			lines = append(lines, indent+line)
		}
	}
	network := ansi.Truncate(f.network, max(1, inner-formLabelWidth-6), "…")
	lines = append(lines,
		"",
		label(containerFieldNetwork, "Sieć")+"‹ "+network+" ›",
		"",
		indent+selectedButtonStyle.Render("Utwórz i uruchom"),
	)
	switch {
	case f.busy:
		lines = append(lines, "", "Tworzenie…")
	case f.err != nil:
		lines = append(lines, "", errorStyle.Width(inner).Render(f.err.Error()))
	}
	return dialogStyle.Align(lipgloss.Left).Width(min(formWidth, width)).Render(strings.Join(lines, "\n"))
}

func (f *containerForm) click(m *Model, lines []string, line, col int) tea.Cmd {
	if f.busy {
		return nil
	}
	switch at := line - popupTop; {
	case at == containerNameLine:
		f.setFocus(containerFieldName)
	case at >= containerEnvLine && at < containerEnvLine+f.env.Height():
		f.setFocus(containerFieldEnv)
	case at == f.networkLine():
		f.setFocus(containerFieldNetwork)
		if i := strings.Index(lines[line], "‹"); i >= 0 && col <= lipgloss.Width(lines[line][:i])+1 {
			if col >= lipgloss.Width(lines[line][:i]) {
				f.moveNetwork(-1)
			}
		} else {
			f.moveNetwork(1)
		}
	case at == f.submitLine() && buttonHit(lines[line], col, "Utwórz i uruchom"):
		return m.submitContainer()
	}
	return nil
}

// containerFormKeyMap to skróty formularza kontenera.
type containerFormKeyMap struct {
	Next    key.Binding
	Prev    key.Binding
	Change  key.Binding // tylko przy wyborze sieci
	NewLine key.Binding // tylko w polu zmiennych
	Submit  key.Binding
	Cancel  key.Binding
	Quit    key.Binding
}

func newContainerFormKeyMap() containerFormKeyMap {
	return containerFormKeyMap{
		Next:    key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "następne")),
		Prev:    key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "poprzednie")),
		Change:  key.NewBinding(key.WithKeys("left", "right", "space"), key.WithHelp("←/→", "zmień")),
		NewLine: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "nowa linia")),
		Submit:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "utwórz")),
		Cancel:  key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "anuluj")),
		Quit:    key.NewBinding(key.WithKeys("ctrl+c")),
	}
}

// helpKeys pokazuje, co robi Enter w aktywnym polu.
func (f *containerForm) helpKeys() containerFormKeyMap {
	k := f.keys
	k.Change.SetEnabled(f.focus == containerFieldNetwork)
	k.NewLine.SetEnabled(f.focus == containerFieldEnv)
	k.Submit.SetEnabled(f.focus != containerFieldEnv)
	return k
}

// ShortHelp implementuje help.KeyMap.
func (k containerFormKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Next, k.Prev, k.Change, k.NewLine, k.Submit, k.Cancel}
}

// FullHelp implementuje help.KeyMap.
func (k containerFormKeyMap) FullHelp() [][]key.Binding { return [][]key.Binding{k.ShortHelp()} }
