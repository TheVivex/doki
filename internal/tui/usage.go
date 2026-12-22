package tui

import (
	"context"
	"fmt"
	"maps"
	"time"

	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

// usageTimeout wystarcza na pomiar kilkuset kontenerów.
const usageTimeout = 30 * time.Second

// usageMsg niesie zużycie zasobów kontenerów z listy, według ID.
type usageMsg map[string]docker.Usage

// fetchUsage mierzy działające kontenery z listy, o ile jest ona na ekranie,
// a poprzedni pomiar już się skończył.
func (m *Model) fetchUsage() tea.Cmd {
	if m.measuring || m.section != sectionContainers || m.view != nil {
		return nil
	}
	var ids []string
	for _, c := range m.containers.items {
		if c.Active {
			ids = append(ids, c.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	m.measuring = true
	source := m.source
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), usageTimeout)
		defer cancel()
		return usageMsg(source.Usage(ctx, ids))
	}
}

func (m *Model) handleUsage(msg usageMsg) {
	m.measuring = false
	// Mapę czyta też lista, więc zmienia się jej zawartość, a nie sama mapa.
	clear(m.usage)
	maps.Copy(m.usage, msg)
	m.containers.updateRows()
}

// usageCells zwraca zawartość kolumn CPU i PAMIĘĆ.
func usageCells(c docker.Container, usage map[string]docker.Usage) (cpu, memory string) {
	if !c.Active {
		return "", ""
	}
	u, ok := usage[c.ID]
	if !ok {
		return "…", "…"
	}
	return fmt.Sprintf("%.1f%%", u.CPU*100), fmt.Sprintf("%.1f%%", u.Memory*100)
}
