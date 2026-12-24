package tui

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

// projectMsg i projectStatsMsg niosą dane dla widoku view.
type (
	projectMsg struct {
		view       *projectView
		containers []docker.Details
		err        error
	}
	projectStatsMsg struct {
		view  *projectView
		stats map[string]docker.Stats
		err   error
	}
)

// projectView to podsumowanie całego projektu Compose na żywo.
type projectView struct {
	livePage
	source  Source
	project docker.Project

	loaded     bool // przyszła już pierwsza poprawna odpowiedź
	containers []docker.Details
	err        error
	stats      map[string]docker.Stats // według ID; nil przed pierwszym pomiarem
	statsErr   error
}

// handleComposeKey obsługuje skróty listy projektów.
func (m *Model) handleComposeKey(msg tea.KeyPressMsg) tea.Cmd {
	keys := newComposeKeyMap(m.keys)
	switch {
	case key.Matches(msg, keys.Open):
		return m.openProjectContainers()
	case key.Matches(msg, keys.Summary):
		return m.openProject()
	case key.Matches(msg, keys.Logs):
		return m.openProjectLogs()
	case key.Matches(msg, keys.Edit):
		return m.openComposeFile()
	case key.Matches(msg, keys.Toggle):
		m.askToggleProject()
	case key.Matches(msg, keys.Restart):
		m.askRestartProject()
	case key.Matches(msg, keys.Reset):
		m.askResetProject()
	case key.Matches(msg, keys.Down):
		m.askDownProject()
	default:
		return m.projects.handleKey(msg)
	}
	return nil
}

// openProject otwiera podsumowanie zaznaczonego projektu.
func (m *Model) openProject() tea.Cmd {
	p, ok := m.projects.selected()
	if !ok {
		return nil
	}
	v := &projectView{livePage: newLivePage(newDetailsKeyMap(m.keys)), source: m.source, project: p}
	m.openView(v)
	return tea.Batch(v.fetchContainers(0), v.fetchStats(0))
}

// openProjectLogs otwiera wspólne logi kontenerów zaznaczonego projektu.
func (m *Model) openProjectLogs() tea.Cmd {
	p, ok := m.projects.selected()
	if !ok {
		return nil
	}
	logs := newLogsView("projekt "+p.Name, openLogStream(m.source.FollowProjectLogs, p.Name), newLogsKeyMap(m.keys))
	m.openView(logs)
	return logs.stream.next()
}

func (v *projectView) fetchContainers(delay time.Duration) tea.Cmd {
	return func() tea.Msg {
		v.wait(delay)
		ctx, cancel := context.WithTimeout(v.ctx, requestTimeout)
		defer cancel()
		containers, err := v.source.DescribeProject(ctx, v.project.Name)
		return projectMsg{view: v, containers: containers, err: err}
	}
}

func (v *projectView) fetchStats(delay time.Duration) tea.Cmd {
	return func() tea.Msg {
		v.wait(delay)
		ctx, cancel := context.WithTimeout(v.ctx, statsTimeout)
		defer cancel()
		stats, err := v.source.ProjectStats(ctx, v.project.Name)
		return projectStatsMsg{view: v, stats: stats, err: err}
	}
}

func (v *projectView) handleContainers(msg projectMsg) tea.Cmd {
	v.err = msg.err
	if msg.err == nil {
		v.loaded = true
		v.containers = msg.containers
	}
	v.refresh()
	return v.fetchContainers(detailsInterval)
}

func (v *projectView) handleStats(msg projectStatsMsg) tea.Cmd {
	v.stats, v.statsErr = msg.stats, msg.err
	v.refresh()
	return v.fetchStats(statsInterval)
}

func (v *projectView) setSize(width, height int) {
	v.resize(width, height)
	v.refresh()
}

func (v *projectView) refresh() {
	if v.loaded {
		v.setLines(v.render(v.viewport.Width()))
	}
}

func (*projectView) name() string { return "Opis projektu" }

func (v *projectView) title() string {
	title := " · projekt: " + v.project.Name
	if v.loaded && v.err != nil {
		title += " · dane nieaktualne: " + v.err.Error()
	}
	return title
}

func (v *projectView) content(width int) string {
	switch {
	case v.loaded:
		return v.viewport.View()
	case v.err != nil:
		return errorStyle.Width(width).Render("Nie udało się pobrać opisu projektu: " + v.err.Error())
	default:
		return "Pobieranie opisu projektu…"
	}
}

func (v *projectView) render(width int) []string {
	p := &detailsPage{width: width}
	active := 0
	for _, c := range v.containers {
		if c.Active {
			active++
		}
	}

	p.section("Projekt")
	p.row("Nazwa", v.project.Name)
	p.row("Status", projectStatus(active, len(v.containers)))
	p.row("Plik", strings.ReplaceAll(v.project.ConfigFiles, ",", ", "))
	p.row("Katalog", v.project.WorkingDir)
	if len(v.containers) == 0 {
		p.section("Usługi")
		p.text("Projekt nie ma już kontenerów.")
		return p.lines
	}

	p.section("Zużycie zasobów (razem)")
	switch {
	case active == 0:
		p.text("Żaden kontener nie działa.")
	case v.statsErr != nil:
		p.text(errorStyle.Render("Nie udało się pobrać statystyk: " + v.statsErr.Error()))
	case v.stats == nil:
		p.text("Mierzenie…")
	default:
		v.renderTotals(p)
	}

	p.section("Usługi")
	for i, c := range v.containers {
		if i > 0 {
			p.lines = append(p.lines, "")
		}
		v.renderService(p, c)
	}

	v.renderNetworks(p)
	v.renderMounts(p)
	return p.lines
}

func (v *projectView) renderTotals(p *detailsPage) {
	var sum docker.Stats
	hostMemory := uint64(0) // znana tylko z kontenerów bez własnego limitu
	for _, c := range v.containers {
		s, ok := v.stats[c.ID]
		if !ok || !c.Active {
			continue
		}
		sum.CPUPercent += s.CPUPercent
		sum.CPUs = max(sum.CPUs, s.CPUs)
		sum.Memory += s.Memory
		sum.Pids += s.Pids
		sum.NetRx += s.NetRx
		sum.NetTx += s.NetTx
		sum.DiskRead += s.DiskRead
		sum.DiskWrite += s.DiskWrite
		if c.MemoryLimit == 0 {
			hostMemory = max(hostMemory, s.MemoryLimit)
		}
	}
	p.row("Procesor", cpuUsage(sum.CPUPercent, float64(sum.CPUs)))
	p.row("Pamięć", memoryUsage(sum.Memory, hostMemory))
	p.row("Procesy", strconv.FormatUint(sum.Pids, 10))
	p.row("Sieć", fmt.Sprintf("odebrane %s, wysłane %s", formatBytes(sum.NetRx), formatBytes(sum.NetTx)))
	p.row("Dysk", fmt.Sprintf("odczyt %s, zapis %s", formatBytes(sum.DiskRead), formatBytes(sum.DiskWrite)))
}

func (v *projectView) renderService(p *detailsPage, c docker.Details) {
	state := c.State
	if c.Health != "" {
		state += " (" + c.Health + ")"
	}
	if !c.Active && !c.Finished.IsZero() {
		state += fmt.Sprintf(", kod wyjścia %d, %s", c.ExitCode, formatTime(c.Finished))
	}
	p.lines = append(p.lines, "  "+usageStyle.Render(orDefault(c.Service, c.Name)))
	p.row("  Stan", state)
	if c.OOMKilled {
		p.row("  Uwaga", errorStyle.Render("zabity z powodu braku pamięci (OOM)"))
	}
	if c.Error != "" {
		p.row("  Błąd", errorStyle.Render(c.Error))
	}
	p.row("  Kontener", c.Name)
	p.row("  Obraz", c.Image)
	p.row("  Porty", c.Ports)
	if !c.Active {
		return
	}
	p.row("  Uruchomiony", formatTime(c.Started))
	if s, ok := v.stats[c.ID]; ok {
		cpus := float64(s.CPUs)
		if c.CPULimit > 0 {
			cpus = c.CPULimit
		}
		p.row("  Procesor", cpuUsage(s.CPUPercent, cpus))
		p.row("  Pamięć", memoryUsage(s.Memory, s.MemoryLimit))
	}
}

func (v *projectView) renderNetworks(p *detailsPage) {
	members := map[string][]string{}
	for _, c := range v.containers {
		for _, n := range c.Networks {
			member := orDefault(c.Service, c.Name)
			if len(n.IPs) > 0 {
				member += " " + strings.Join(n.IPs, " ")
			}
			members[n.Name] = append(members[n.Name], member)
		}
	}
	p.section("Sieci")
	if len(members) == 0 {
		p.text("Brak.")
	}
	for _, name := range slices.Sorted(maps.Keys(members)) {
		p.text(name)
		for _, member := range members[name] {
			p.row("", member)
		}
	}
}

func (v *projectView) renderMounts(p *detailsPage) {
	p.section("Podpięte lokalizacje")
	found := false
	for _, c := range v.containers {
		for _, m := range c.Mounts {
			found = true
			access := "odczyt i zapis"
			if m.ReadOnly {
				access = "tylko odczyt"
			}
			p.row(orDefault(c.Service, c.Name), fmt.Sprintf("%s (%s, %s)", m.Destination, m.Type, access))
			p.row("  Wolumen", m.Name)
			p.row("  Na hoście", m.Source)
		}
	}
	if !found {
		p.text("Brak.")
	}
}

func projectStatus(active, all int) string {
	switch {
	case active == 0:
		return "zatrzymany"
	case active < all:
		return fmt.Sprintf("częściowo (%d/%d)", active, all)
	default:
		return fmt.Sprintf("działa (%d)", active)
	}
}

func cpuUsage(percent, cpus float64) string {
	return usageBar(percent/100, cpus) + fmt.Sprintf("  %.2f z %s rdzeni", percent/100, formatCPUs(cpus))
}

// memoryUsage pomija pasek, gdy nie wiadomo, od czego liczyć procent.
func memoryUsage(used, limit uint64) string {
	if limit == 0 {
		return formatBytes(used)
	}
	return usageBar(float64(used), float64(limit)) + fmt.Sprintf("  %s z %s", formatBytes(used), formatBytes(limit))
}
