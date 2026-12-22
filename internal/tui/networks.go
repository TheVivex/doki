package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

type (
	// networksMsg niesie wynik pobrania listy sieci.
	networksMsg struct {
		networks []docker.NetworkInfo
		err      error
	}
	// networkMsg niesie szczegóły sieci dla widoku view.
	networkMsg struct {
		view    *networkView
		details docker.NetworkDetails
		err     error
	}
)

func newNetworkList(keys table.KeyMap, actions map[string]*action) list[docker.NetworkInfo] {
	return newList("sieci", keys,
		[]column{
			{title: "NAZWA", weight: 5},
			{title: "KONTENERY", weight: 5},
			{title: "STEROWNIK", fixed: 9},
			{title: "PODSIEĆ", fixed: 18},
		},
		networkKey,
		func(n docker.NetworkInfo) table.Row {
			used := orDefault(strings.Join(n.UsedBy, ", "), "nieużywana")
			if a := actions[networkKey(n)]; a != nil {
				used = a.label
			}
			return table.Row{n.Name, used, n.Driver, strings.Join(n.Subnets, ", ")}
		},
	)
}

// networkKey nie może się pomylić z identyfikatorami z innych list.
func networkKey(n docker.NetworkInfo) string { return "network:" + n.ID }

func (m Model) fetchNetworks() tea.Cmd {
	return fetch(m.source.Networks, func(items []docker.NetworkInfo, err error) tea.Msg {
		return networksMsg{networks: items, err: err}
	})
}

// handleNetworksKey obsługuje skróty listy sieci.
func (m *Model) handleNetworksKey(msg tea.KeyPressMsg) tea.Cmd {
	keys := newNetworksKeyMap(m.keys)
	switch {
	case key.Matches(msg, keys.New):
		m.openNetworkForm()
		return nil
	case key.Matches(msg, m.keys.Details):
		return m.openNetwork()
	case key.Matches(msg, m.keys.Delete):
		m.askRemoveNetwork()
		return nil
	default:
		return m.networks.handleKey(msg)
	}
}

func (m *Model) askRemoveNetwork() {
	n, ok := m.networks.selected()
	switch {
	case !ok:
	case n.Builtin:
		m.showError(fmt.Sprintf("Sieć %s jest wbudowana w Dockera i nie można jej usunąć.", n.Name))
	case len(n.UsedBy) > 0:
		// Sieć samych zatrzymanych kontenerów Docker by usunął, ale potem
		// nie dałoby się ich uruchomić.
		m.showError(fmt.Sprintf("Sieci %s używają kontenery: %s. Najpierw trzeba je usunąć.", n.Name, strings.Join(n.UsedBy, ", ")))
	default:
		m.ask(operation{
			section:  sectionNetworks,
			id:       networkKey(n),
			question: fmt.Sprintf("Usunąć sieć %s?", n.Name),
			label:    "usuwanie…",
			failure:  "Nie udało się usunąć sieci " + n.Name,
			run:      func(ctx context.Context) error { return m.source.RemoveNetwork(ctx, n.ID) },
		})
	}
}

// networkView to ekran ze szczegółami sieci.
type networkView struct {
	livePage
	source  Source
	network docker.NetworkInfo
	details *docker.NetworkDetails // nil przed pierwszą odpowiedzią
	err     error
}

// openNetwork otwiera szczegóły zaznaczonej sieci.
func (m *Model) openNetwork() tea.Cmd {
	n, ok := m.networks.selected()
	if !ok {
		return nil
	}
	v := &networkView{livePage: newLivePage(newDetailsKeyMap(m.keys)), source: m.source, network: n}
	m.openView(v)
	return v.fetchDetails(0)
}

func (v *networkView) fetchDetails(delay time.Duration) tea.Cmd {
	return func() tea.Msg {
		v.wait(delay)
		ctx, cancel := context.WithTimeout(v.ctx, requestTimeout)
		defer cancel()
		details, err := v.source.DescribeNetwork(ctx, v.network.ID)
		return networkMsg{view: v, details: details, err: err}
	}
}

func (v *networkView) handleDetails(msg networkMsg) tea.Cmd {
	v.err = msg.err
	if msg.err == nil {
		v.details = &msg.details
	}
	v.refresh()
	return v.fetchDetails(detailsInterval)
}

func (v *networkView) setSize(width, height int) {
	v.resize(width, height)
	v.refresh()
}

func (v *networkView) refresh() {
	if v.details != nil {
		v.setLines(v.render(v.viewport.Width()))
	}
}

func (*networkView) name() string { return "Opis sieci" }

func (v *networkView) title() string {
	title := " · sieć: " + v.network.Name
	if v.details != nil && v.err != nil {
		title += " · dane nieaktualne: " + v.err.Error()
	}
	return title
}

func (v *networkView) content(width int) string {
	switch {
	case v.details != nil:
		return v.viewport.View()
	case v.err != nil:
		return errorStyle.Width(width).Render("Nie udało się pobrać szczegółów sieci: " + v.err.Error())
	default:
		return "Pobieranie szczegółów sieci…"
	}
}

func (v *networkView) render(width int) []string {
	d := v.details
	p := &detailsPage{width: width}

	p.section("Sieć")
	p.row("Nazwa", d.Name)
	p.row("ID", shortID(d.ID))
	p.row("Projekt", d.Project)
	p.row("Utworzona", formatTime(d.Created))
	p.row("Sterownik", d.Driver)
	p.row("Zasięg", d.Scope)

	p.section("Adresy")
	p.row("Podsieć", orDefault(strings.Join(d.Subnets, ", "), "brak"))
	p.row("Brama", strings.Join(d.Gateways, ", "))
	ipv6, access := "wyłączone", "tak"
	if d.IPv6 {
		ipv6 = "włączone"
	}
	if d.Internal {
		access = "nie (sieć wewnętrzna)"
	}
	p.row("IPv6", ipv6)
	if d.Driver != "null" { // sieć none nie łączy z niczym
		p.row("Wyjście na świat", access)
	}

	p.section("Podłączone kontenery")
	if len(d.Users) == 0 {
		p.text("Brak.")
	}
	for i, u := range d.Users {
		if i > 0 {
			p.lines = append(p.lines, "")
		}
		p.lines = append(p.lines, "  "+usageStyle.Render(u.Container))
		p.row("  Stan", u.Status)
		p.row("  Adres IP", strings.Join(u.Endpoint.IPs, ", "))
		p.row("  MAC", u.Endpoint.MAC)
		p.row("  Aliasy", strings.Join(u.Endpoint.Aliases, ", "))
	}

	p.list("Opcje", d.Options)
	p.list("Etykiety", d.Labels)
	return p.lines
}

// networksKeyMap to skróty listy sieci.
type networksKeyMap struct {
	keyMap
	New key.Binding
}

func newNetworksKeyMap(k keyMap) networksKeyMap {
	return networksKeyMap{keyMap: k, New: key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "nowa"))}
}

// ShortHelp implementuje help.KeyMap.
func (k networksKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Menu, k.Details, k.New, k.Delete, k.Help, k.Quit}
}

// FullHelp implementuje help.KeyMap.
func (k networksKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Table.LineUp, k.Table.LineDown, k.Table.PageUp, k.Table.PageDown, k.Table.GotoTop, k.Table.GotoBottom},
		{k.Details, k.New, k.Delete, k.Refresh, k.Menu},
		{k.Help, k.Quit},
	}
}
