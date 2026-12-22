package tui

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

// volumeSizeTimeout jest długi, bo Docker czyta z dysku wszystkie wolumeny.
const volumeSizeTimeout = 5 * time.Minute

// volumeMsg i volumeSizeMsg niosą dane dla widoku view.
type (
	volumeMsg struct {
		view    *volumeView
		details docker.VolumeDetails
		err     error
	}
	volumeSizeMsg struct {
		view *volumeView
		size int64
		err  error
	}
)

// volumeView to ekran ze szczegółami wolumenu.
type volumeView struct {
	livePage
	source Source
	volume docker.Volume

	details *docker.VolumeDetails // nil przed pierwszą odpowiedzią
	err     error
	sized   bool // rozmiar jest policzony albo wiadomo, że się nie udało
	size    int64
	sizeErr error
}

// openVolume otwiera szczegóły zaznaczonego wolumenu.
func (m *Model) openVolume() tea.Cmd {
	vol, ok := m.volumes.selected()
	if !ok {
		return nil
	}
	v := &volumeView{livePage: newLivePage(newDetailsKeyMap(m.keys)), source: m.source, volume: vol}
	m.openView(v)
	return tea.Batch(v.fetchDetails(0), v.fetchSize())
}

func (v *volumeView) fetchDetails(delay time.Duration) tea.Cmd {
	return func() tea.Msg {
		v.wait(delay)
		ctx, cancel := context.WithTimeout(v.ctx, requestTimeout)
		defer cancel()
		details, err := v.source.DescribeVolume(ctx, v.volume.Name)
		return volumeMsg{view: v, details: details, err: err}
	}
}

// fetchSize liczy rozmiar raz na otwarcie widoku, bo obciąża to dysk.
func (v *volumeView) fetchSize() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(v.ctx, volumeSizeTimeout)
		defer cancel()
		size, err := v.source.VolumeSize(ctx, v.volume.Name)
		return volumeSizeMsg{view: v, size: size, err: err}
	}
}

func (v *volumeView) handleDetails(msg volumeMsg) tea.Cmd {
	v.err = msg.err
	if msg.err == nil {
		v.details = &msg.details
	}
	v.refresh()
	return v.fetchDetails(detailsInterval)
}

func (v *volumeView) handleSize(msg volumeSizeMsg) {
	v.sized, v.size, v.sizeErr = true, msg.size, msg.err
	v.refresh()
}

func (v *volumeView) setSize(width, height int) {
	v.resize(width, height)
	v.refresh()
}

func (v *volumeView) refresh() {
	if v.details != nil {
		v.setLines(v.render(v.viewport.Width()))
	}
}

func (*volumeView) name() string { return "Opis wolumenu" }

func (v *volumeView) title() string {
	title := " · wolumen: " + volumeName(v.volume)
	if v.details != nil && v.err != nil {
		title += " · dane nieaktualne: " + v.err.Error()
	}
	return title
}

func (v *volumeView) content(width int) string {
	switch {
	case v.details != nil:
		return v.viewport.View()
	case v.err != nil:
		return errorStyle.Width(width).Render("Nie udało się pobrać szczegółów wolumenu: " + v.err.Error())
	default:
		return "Pobieranie szczegółów wolumenu…"
	}
}

func (v *volumeView) render(width int) []string {
	d := v.details
	p := &detailsPage{width: width}

	p.section("Wolumen")
	p.row("Nazwa", d.Name)
	switch {
	case !v.sized:
		p.row("Rozmiar", "liczenie…")
	case v.sizeErr != nil:
		p.row("Rozmiar", "nieznany: "+v.sizeErr.Error())
	default:
		p.row("Rozmiar", formatSize(v.size))
	}
	p.row("Projekt", d.Project)
	p.row("Utworzony", formatTime(d.Created))
	p.row("Sterownik", d.Driver)
	p.row("Zasięg", d.Scope)
	p.row("Na hoście", d.Mountpoint)

	p.section("Używany przez")
	if len(d.Users) == 0 {
		p.text("Żaden kontener.")
	}
	for i, u := range d.Users {
		if i > 0 {
			p.lines = append(p.lines, "")
		}
		access := "odczyt i zapis"
		if u.ReadOnly {
			access = "tylko odczyt"
		}
		p.lines = append(p.lines, "  "+usageStyle.Render(u.Container))
		p.row("  Stan", u.Status)
		p.row("  Ścieżka", fmt.Sprintf("%s (%s)", u.Destination, access))
	}

	p.list("Opcje", d.Options)
	p.list("Etykiety", d.Labels)
	return p.lines
}
