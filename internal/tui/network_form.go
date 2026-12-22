package tui

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"doki/internal/docker"
)

const (
	formWidth      = 60
	formLabelWidth = 12
	createTimeout  = 30 * time.Second
)

// Pola formularza w kolejności na ekranie.
const (
	fieldName = iota
	fieldSubnet
	fieldInternal
	fieldCount
)

// Linie treści formularza, w które można kliknąć; muszą się zgadzać z box.
const (
	formNameLine     = 2
	formSubnetLine   = 3
	formInternalLine = 5
	formSubmitLine   = 7
)

// networkForm to okienko tworzenia sieci.
type networkForm struct {
	inputs   [fieldInternal]textinput.Model // nazwa i podsieć
	internal bool
	focus    int
	err      error
	busy     bool // Docker tworzy sieć
	keys     formKeyMap
}

// networkCreatedMsg niesie wynik utworzenia sieci z formularza form.
type networkCreatedMsg struct {
	form *networkForm
	name string
	id   string
	err  error
}

func (m *Model) openNetworkForm() {
	f := &networkForm{keys: newFormKeyMap()}
	for i, placeholder := range []string{"np. moja-siec", "puste: Docker wybierze sam"} {
		in := textinput.New()
		in.Prompt = ""
		in.Placeholder = placeholder
		in.CharLimit = 128
		styles := in.Styles()
		styles.Cursor.Blink = false
		in.SetStyles(styles)
		f.inputs[i] = in
	}
	f.setFocus(fieldName)
	m.form = f
	m.layout()
}

func (f *networkForm) setFocus(field int) {
	f.focus = (field + fieldCount) % fieldCount
	for i := range f.inputs {
		if i == f.focus {
			f.inputs[i].Focus()
		} else {
			f.inputs[i].Blur()
		}
	}
}

// handleFormKey obsługuje klawisze otwartego formularza. Litery trafiają do pól,
// więc zwykłe skróty aplikacji są wtedy wyłączone.
func (m *Model) handleFormKey(msg tea.KeyPressMsg) tea.Cmd {
	f := m.form
	switch {
	case key.Matches(msg, f.keys.Quit):
		return tea.Quit
	case key.Matches(msg, f.keys.Cancel):
		m.closeForm()
	case f.busy:
	case key.Matches(msg, f.keys.Next):
		f.setFocus(f.focus + 1)
	case key.Matches(msg, f.keys.Prev):
		f.setFocus(f.focus - 1)
	case key.Matches(msg, f.keys.Submit):
		return m.submitNetwork()
	case f.focus == fieldInternal:
		if key.Matches(msg, f.keys.Toggle) {
			f.internal = !f.internal
		}
	default:
		return f.updateInput(msg)
	}
	return nil
}

func (m *Model) closeForm() {
	m.form = nil
	m.layout()
}

// updateInput przekazuje wpisany lub wklejony tekst do aktywnego pola.
func (f *networkForm) updateInput(msg tea.Msg) tea.Cmd {
	if f.busy || f.focus >= len(f.inputs) {
		return nil
	}
	var cmd tea.Cmd
	f.inputs[f.focus], cmd = f.inputs[f.focus].Update(msg)
	f.err = nil
	return cmd
}

func (m *Model) submitNetwork() tea.Cmd {
	f, source := m.form, m.source
	n, field, err := f.parse(m.networks.items)
	if err != nil {
		f.err = err
		f.setFocus(field)
		return nil
	}
	f.err, f.busy = nil, true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), createTimeout)
		defer cancel()
		id, err := source.CreateNetwork(ctx, n)
		return networkCreatedMsg{form: f, name: n.Name, id: id, err: err}
	}
}

var networkNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// parse sprawdza pola. Przy błędzie zwraca też pole, którego dotyczy.
func (f *networkForm) parse(existing []docker.NetworkInfo) (docker.NewNetwork, int, error) {
	n := docker.NewNetwork{Name: strings.TrimSpace(f.inputs[fieldName].Value()), Internal: f.internal}
	switch {
	case n.Name == "":
		return n, fieldName, errors.New("Podaj nazwę sieci.")
	case !networkNamePattern.MatchString(n.Name):
		return n, fieldName, errors.New("Nazwa może mieć litery bez polskich znaków, cyfry oraz _ . - i musi zaczynać się literą lub cyfrą.")
	case slices.ContainsFunc(existing, func(e docker.NetworkInfo) bool { return e.Name == n.Name }):
		return n, fieldName, fmt.Errorf("Sieć %s już istnieje.", n.Name)
	}

	if text := strings.TrimSpace(f.inputs[fieldSubnet].Value()); text != "" {
		subnet, err := netip.ParsePrefix(text)
		if err != nil {
			return n, fieldSubnet, errors.New("Podsieć musi mieć postać adres/maska, np. 172.30.0.0/16.")
		}
		if subnet != subnet.Masked() {
			return n, fieldSubnet, fmt.Errorf("To adres wewnątrz podsieci. Sama podsieć to %s.", subnet.Masked())
		}
		n.Subnet = subnet
	}
	return n, 0, nil
}

// handleNetworkCreated zamyka formularz po powodzeniu i zaznacza nową sieć.
func (m *Model) handleNetworkCreated(msg networkCreatedMsg) tea.Cmd {
	open := m.form == msg.form
	if msg.err != nil {
		if open {
			m.form.busy, m.form.err = false, msg.err
		} else {
			m.showError(fmt.Sprintf("Nie udało się utworzyć sieci %s: %v", msg.name, msg.err))
		}
		return nil
	}
	if open {
		m.closeForm()
	}
	m.networks.selectNext = networkKey(docker.NetworkInfo{ID: msg.id})
	if cmd := m.refreshSection(sectionNetworks); cmd != nil {
		return cmd
	}
	m.refetch[sectionNetworks] = true
	return nil
}

func (f *networkForm) box(width, _ int) string {
	style := dialogStyle.Align(lipgloss.Left).Width(min(formWidth, width))
	inner := max(1, min(formWidth, width)-style.GetHorizontalFrameSize())

	row := func(field int, label, value string) string {
		marker, labels := "  ", labelStyle
		if field == f.focus {
			marker, labels = "› ", sectionStyle
		}
		return labels.Render(marker) + labels.Width(formLabelWidth).Render(label) + value
	}
	inputs := f.inputs // kopia, żeby rysowanie nie zmieniało stanu
	for i := range inputs {
		inputs[i].SetWidth(max(1, inner-formLabelWidth-3))
	}
	yes, no := selectedButtonStyle, buttonStyle
	if f.internal {
		yes, no = no, yes
	}
	lines := []string{
		sectionStyle.Render("Nowa sieć"),
		"",
		row(fieldName, "Nazwa", inputs[fieldName].View()),
		row(fieldSubnet, "Podsieć", inputs[fieldSubnet].View()),
		"",
		row(fieldInternal, "Internet", yes.Render("Tak")+" "+no.Render("Nie")),
		"",
		strings.Repeat(" ", formLabelWidth+2) + selectedButtonStyle.Render("Utwórz"),
	}
	switch {
	case f.busy:
		lines = append(lines, "", "Tworzenie…")
	case f.err != nil:
		lines = append(lines, "", errorStyle.Width(inner).Render(f.err.Error()))
	}
	return style.Render(strings.Join(lines, "\n"))
}

// formKeyMap to skróty formularza.
type formKeyMap struct {
	Next   key.Binding
	Prev   key.Binding
	Toggle key.Binding
	Submit key.Binding
	Cancel key.Binding
	Quit   key.Binding
}

func newFormKeyMap() formKeyMap {
	return formKeyMap{
		Next:   key.NewBinding(key.WithKeys("tab", "down"), key.WithHelp("↓/tab", "następne")),
		Prev:   key.NewBinding(key.WithKeys("shift+tab", "up"), key.WithHelp("↑", "poprzednie")),
		Toggle: key.NewBinding(key.WithKeys("left", "right", "space"), key.WithHelp("←/→", "zmień")),
		Submit: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "utwórz")),
		Cancel: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "anuluj")),
		Quit:   key.NewBinding(key.WithKeys("ctrl+c")),
	}
}

// ShortHelp implementuje help.KeyMap.
func (k formKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Next, k.Prev, k.Toggle, k.Submit, k.Cancel}
}

// FullHelp implementuje help.KeyMap.
func (k formKeyMap) FullHelp() [][]key.Binding { return [][]key.Binding{k.ShortHelp()} }
