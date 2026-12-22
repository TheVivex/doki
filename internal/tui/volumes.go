package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

// volumesMsg niesie wynik pobrania listy wolumenów.
type volumesMsg struct {
	volumes []docker.Volume
	err     error
}

func newVolumeList(keys table.KeyMap, actions map[string]*action) list[docker.Volume] {
	return newList("wolumenów", keys,
		[]column{
			{title: "NAZWA", weight: 5},
			{title: "KONTENERY", weight: 4},
			{title: "PROJEKT", weight: 3},
			{title: "UTWORZONY", fixed: 10},
		},
		volumeKey,
		func(v docker.Volume) table.Row {
			used := orDefault(strings.Join(v.UsedBy, ", "), "nieużywany")
			if a := actions[volumeKey(v)]; a != nil {
				used = a.label
			}
			created := ""
			if !v.Created.IsZero() {
				created = v.Created.Local().Format("2006-01-02")
			}
			return table.Row{volumeName(v), used, v.Project, created}
		},
	)
}

// volumeKey nie może się pomylić z identyfikatorami z innych list.
func volumeKey(v docker.Volume) string { return "volume:" + v.Name }

// volumeName skraca nazwy wolumenów anonimowych, które są 64-znakowym skrótem.
func volumeName(v docker.Volume) string {
	if len(v.Name) == 64 && strings.Trim(v.Name, "0123456789abcdef") == "" {
		return shortID(v.Name) + "…"
	}
	return v.Name
}

func (m Model) fetchVolumes() tea.Cmd {
	return fetch(m.source.Volumes, func(items []docker.Volume, err error) tea.Msg {
		return volumesMsg{volumes: items, err: err}
	})
}

// handleVolumesKey obsługuje skróty listy wolumenów.
func (m *Model) handleVolumesKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.Details):
		return m.openVolume()
	case key.Matches(msg, m.keys.Delete):
		m.askRemoveVolume()
		return nil
	default:
		return m.volumes.handleKey(msg)
	}
}

func (m *Model) askRemoveVolume() {
	v, ok := m.volumes.selected()
	if !ok {
		return
	}
	name := volumeName(v)
	if len(v.UsedBy) > 0 {
		// Docker i tak by odmówił.
		m.showError(fmt.Sprintf("Wolumenu %s używają kontenery: %s. Najpierw trzeba je usunąć.", name, strings.Join(v.UsedBy, ", ")))
		return
	}
	m.ask(operation{
		section:  sectionVolumes,
		id:       volumeKey(v),
		question: fmt.Sprintf("Usunąć wolumen %s? Wszystkie zapisane w nim dane przepadną.", name),
		label:    "usuwanie…",
		failure:  "Nie udało się usunąć wolumenu " + name,
		run:      func(ctx context.Context) error { return m.source.RemoveVolume(ctx, v.Name) },
	})
}

// volumesKeyMap to skróty listy wolumenów.
type volumesKeyMap struct{ keyMap }

// ShortHelp implementuje help.KeyMap.
func (k volumesKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Menu, k.Details, k.Delete, k.Help, k.Quit}
}

// FullHelp implementuje help.KeyMap.
func (k volumesKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Table.LineUp, k.Table.LineDown, k.Table.PageUp, k.Table.PageDown, k.Table.GotoTop, k.Table.GotoBottom},
		{k.Details, k.Delete, k.Refresh, k.Menu, k.Help, k.Quit},
	}
}
