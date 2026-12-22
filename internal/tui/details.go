package tui

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"doki/internal/docker"
)

const (
	detailsInterval = 2 * time.Second
	statsInterval   = time.Second // plus ok. sekundy samego pomiaru
	statsTimeout    = 10 * time.Second

	detailsLabelWidth = 16
	usageBarWidth     = 20
	detailsTimeFormat = "2006-01-02 15:04:05"
)

// detailsMsg i statsMsg niosą dane dla widoku view; dane dla widoku już
// zamkniętego są pomijane.
type (
	detailsMsg struct {
		view    *detailsView
		details docker.Details
		err     error
	}
	statsMsg struct {
		view  *detailsView
		stats docker.Stats
		err   error
	}
)

// detailsView to ekran z opisem kontenera i zużyciem zasobów na żywo.
type detailsView struct {
	livePage
	source    Source
	container docker.Container

	details  *docker.Details // nil przed pierwszą odpowiedzią
	err      error
	stats    *docker.Stats
	statsErr error
}

func newDetailsView(source Source, c docker.Container, keys detailsKeyMap) *detailsView {
	return &detailsView{livePage: newLivePage(keys), source: source, container: c}
}

func (d *detailsView) fetchDetails(delay time.Duration) tea.Cmd {
	return func() tea.Msg {
		d.wait(delay)
		ctx, cancel := context.WithTimeout(d.ctx, requestTimeout)
		defer cancel()
		details, err := d.source.Describe(ctx, d.container.ID)
		return detailsMsg{view: d, details: details, err: err}
	}
}

func (d *detailsView) fetchStats(delay time.Duration) tea.Cmd {
	return func() tea.Msg {
		d.wait(delay)
		ctx, cancel := context.WithTimeout(d.ctx, statsTimeout)
		defer cancel()
		stats, err := d.source.Stats(ctx, d.container.ID)
		return statsMsg{view: d, stats: stats, err: err}
	}
}

func (d *detailsView) handleDetails(msg detailsMsg) tea.Cmd {
	d.err = msg.err
	if msg.err == nil {
		d.details = &msg.details
		if !msg.details.Active {
			d.stats = nil // po ponownym starcie stary pomiar byłby mylący
		}
	}
	d.refresh()
	return d.fetchDetails(detailsInterval)
}

func (d *detailsView) handleStats(msg statsMsg) tea.Cmd {
	d.stats, d.statsErr = nil, msg.err
	if msg.err == nil {
		d.stats = &msg.stats
	}
	d.refresh()
	return d.fetchStats(statsInterval)
}

func (d *detailsView) setSize(width, height int) {
	d.resize(width, height)
	d.refresh()
}

func (d *detailsView) refresh() {
	if d.details != nil {
		d.setLines(d.render(d.viewport.Width()))
	}
}

func (*detailsView) name() string { return "Opis kontenera" }

func (d *detailsView) title() string {
	title := " · opis: " + d.container.Name
	if d.details != nil && d.err != nil {
		title += " · dane nieaktualne: " + d.err.Error()
	}
	return title
}

func (d *detailsView) content(width int) string {
	switch {
	case d.details != nil:
		return d.viewport.View()
	case d.err != nil:
		return errorStyle.Width(width).Render("Nie udało się pobrać opisu kontenera: " + d.err.Error())
	default:
		return "Pobieranie opisu kontenera…"
	}
}

func (d *detailsView) render(width int) []string {
	c := d.details
	p := &detailsPage{width: width}

	p.section("Kontener")
	p.row("Nazwa", c.Name)
	p.row("ID", shortID(c.ID))
	p.row("Obraz", c.Image)
	p.row("Polecenie", c.Command)
	p.row("Użytkownik", orDefault(c.User, "domyślny (zwykle root)"))
	p.row("Katalog roboczy", c.WorkingDir)
	p.row("Utworzony", formatTime(c.Created))

	p.section("Stan")
	p.row("Stan", c.State)
	p.row("Zdrowie", c.Health)
	p.row("Uruchomiony", formatTime(c.Started))
	if !c.Active && !c.Finished.IsZero() {
		p.row("Zakończony", formatTime(c.Finished))
		p.row("Kod wyjścia", strconv.Itoa(c.ExitCode))
	}
	if c.OOMKilled {
		p.row("Uwaga", errorStyle.Render("zabity z powodu braku pamięci (OOM)"))
	}
	if c.Error != "" {
		p.row("Błąd", errorStyle.Render(c.Error))
	}
	p.row("Auto-restart", orDefault(c.Restart, "no"))
	p.row("Liczba restartów", strconv.Itoa(c.RestartCount))

	p.section("Zużycie zasobów")
	switch s := d.stats; {
	case !c.Active:
		p.text("Kontener nie działa.")
	case d.statsErr != nil:
		p.text(errorStyle.Render("Nie udało się pobrać statystyk: " + d.statsErr.Error()))
	case s == nil:
		p.text("Mierzenie…")
	default:
		cpus := float64(s.CPUs)
		if c.CPULimit > 0 {
			cpus = c.CPULimit
		}
		p.row("Procesor", cpuUsage(s.CPUPercent, cpus))
		p.row("Pamięć", memoryUsage(s.Memory, s.MemoryLimit))
		p.row("Procesy", strconv.FormatUint(s.Pids, 10))
		p.row("Sieć", fmt.Sprintf("odebrane %s, wysłane %s", formatBytes(s.NetRx), formatBytes(s.NetTx)))
		p.row("Dysk", fmt.Sprintf("odczyt %s, zapis %s", formatBytes(s.DiskRead), formatBytes(s.DiskWrite)))
	}

	p.section("Przydzielone zasoby")
	const noLimit = "bez limitu"
	cpu, memory, pids := noLimit, noLimit, noLimit
	if c.CPULimit > 0 {
		cpu = formatCPUs(c.CPULimit) + " rdzeni"
	}
	if c.MemoryLimit > 0 {
		memory = formatBytes(uint64(c.MemoryLimit))
	}
	if c.PidsLimit > 0 {
		pids = strconv.FormatInt(c.PidsLimit, 10)
	}
	p.row("Procesor", cpu)
	p.row("Wybrane rdzenie", c.CPUSet)
	if c.CPUShares > 0 {
		p.row("Waga procesora", strconv.FormatInt(c.CPUShares, 10))
	}
	p.row("Pamięć", memory)
	if c.MemoryReservation > 0 {
		p.row("Rezerwacja", formatBytes(uint64(c.MemoryReservation)))
	}
	switch {
	case c.SwapLimit < 0:
		p.row("Swap", noLimit)
	case c.SwapLimit > 0:
		p.row("Swap", formatBytes(uint64(c.SwapLimit)))
	}
	p.row("Procesy", pids)

	p.section("Sieć")
	p.row("Tryb", c.NetworkMode)
	p.row("Porty", orDefault(c.Ports, "brak"))
	for _, n := range c.Networks {
		p.row("Sieć", n.Name)
		p.row("  Adres IP", strings.Join(n.IPs, ", "))
		p.row("  Brama", n.Gateway)
		p.row("  MAC", n.MAC)
		p.row("  Aliasy", strings.Join(n.Aliases, ", "))
	}

	p.section("Podpięte lokalizacje")
	if len(c.Mounts) == 0 {
		p.text("Brak.")
	}
	for _, m := range c.Mounts {
		access := "odczyt i zapis"
		if m.ReadOnly {
			access = "tylko odczyt"
		}
		p.row(m.Type, fmt.Sprintf("%s (%s)", m.Destination, access))
		p.row("  Wolumen", m.Name)
		p.row("  Na hoście", m.Source)
	}
	return p.lines
}

// detailsPage składa opis z sekcji i wierszy „etykieta wartość”.
type detailsPage struct {
	width int
	lines []string
}

func (p *detailsPage) section(name string) {
	if len(p.lines) > 0 {
		p.lines = append(p.lines, "")
	}
	p.lines = append(p.lines, sectionStyle.Render(name))
}

// row dodaje wiersz; wiersze bez wartości są pomijane.
func (p *detailsPage) row(label, value string) {
	if value == "" {
		return
	}
	left := labelStyle.Width(detailsLabelWidth + 3).Render("  " + label)
	p.add(left, value)
}

// list dodaje sekcję z pozycjami; pusta jest pomijana.
func (p *detailsPage) list(name string, items []string) {
	if len(items) == 0 {
		return
	}
	p.section(name)
	for _, item := range items {
		p.text(item)
	}
}

func (p *detailsPage) text(value string) { p.add("  ", value) }

// add zawija wartość, wcinając dalsze wiersze pod pierwszy.
func (p *detailsPage) add(left, value string) {
	indent := lipgloss.Width(left)
	for i, line := range strings.Split(ansi.Wrap(value, max(1, p.width-indent), ""), "\n") {
		if i > 0 {
			left = strings.Repeat(" ", indent)
		}
		p.lines = append(p.lines, left+line)
	}
}

// usageBar rysuje pasek zużycia z procentem.
func usageBar(used, limit float64) string {
	if limit <= 0 {
		return "–"
	}
	share := min(1, max(0, used/limit))
	full := int(math.Round(share * usageBarWidth))
	style := usageStyle
	if share >= 0.9 {
		style = errorStyle
	}
	return style.Render(strings.Repeat("█", full)) +
		labelStyle.Render(strings.Repeat("░", usageBarWidth-full)) +
		fmt.Sprintf(" %5.1f%%", share*100)
}

func formatBytes(n uint64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v, unit := float64(n), ""
	for _, unit = range []string{"KiB", "MiB", "GiB", "TiB"} {
		v /= 1024
		if v < 1024 {
			break
		}
	}
	return fmt.Sprintf("%.1f %s", v, unit)
}

// formatSize podaje rozmiar w jednostkach dziesiętnych, tak jak docker images.
func formatSize(n int64) string {
	if n < 1000 {
		return fmt.Sprintf("%d B", n)
	}
	v, unit := float64(n), ""
	for _, unit = range []string{"kB", "MB", "GB", "TB"} {
		v /= 1000
		if v < 999.5 {
			break
		}
	}
	return fmt.Sprintf("%.3g %s", v, unit)
}

func formatCPUs(n float64) string {
	return strconv.FormatFloat(math.Round(n*100)/100, 'f', -1, 64)
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format(detailsTimeFormat)
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
