package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

const (
	pruneID       = "images:prune"
	pruneMaxNames = 5 // ile nazw wymienić w pytaniu
)

// pruneMsg niesie świeżą listę obrazów, z której powstanie pytanie.
type pruneMsg struct {
	images []docker.Image
	err    error
}

// findUnusedImages pobiera obrazy na nowo, bo lista na ekranie mogłaby być
// nieaktualna albo jeszcze niewczytana.
func (m *Model) findUnusedImages() tea.Cmd {
	if m.actions[pruneID] != nil {
		return nil
	}
	return fetch(m.source.Images, func(images []docker.Image, err error) tea.Msg {
		return pruneMsg{images: images, err: err}
	})
}

// askPrune pyta o usunięcie wszystkich obrazów, których nie używa żaden kontener.
func (m *Model) askPrune(msg pruneMsg) {
	if m.section != sectionImages || m.view != nil || m.menu != nil || m.confirm != nil || m.create != nil {
		return // użytkownik zajął się już czymś innym
	}
	if msg.err != nil {
		m.showError("Nie udało się pobrać listy obrazów: " + msg.err.Error())
		return
	}

	var refs, names []string
	var size int64
	seen := map[string]bool{}
	for _, img := range msg.images {
		if img.Containers > 0 || slices.Contains(refs, img.Ref()) {
			continue
		}
		refs = append(refs, img.Ref())
		names = append(names, imageName(img))
		if !seen[img.ID] {
			seen[img.ID] = true
			size += img.Size
		}
	}
	if len(refs) == 0 {
		m.showInfo("Nie ma nieużywanych obrazów.")
		return
	}

	list := strings.Join(names[:min(len(names), pruneMaxNames)], "\n")
	if more := len(names) - pruneMaxNames; more > 0 {
		list += fmt.Sprintf("\n… i jeszcze %d", more)
	}
	m.ask(operation{
		section: sectionImages,
		id:      pruneID,
		// Obrazy mogą mieć wspólne warstwy, więc suma to górna granica.
		question: fmt.Sprintf("Usunąć wszystkie nieużywane obrazy (%d, do %s)?\n\n%s", len(refs), formatSize(size), list),
		success:  fmt.Sprintf("Usunięto nieużywane obrazy (%d).", len(refs)),
		failure:  "Nie udało się usunąć części obrazów",
		timeout:  applyTimeout,
		run:      func(ctx context.Context) error { return removeImages(ctx, m.source, refs) },
	})
}

// removeImages usuwa dokładnie te obrazy, na które zgodził się użytkownik.
// Jeśli któryś jest już w użyciu, Docker odmówi, a pozostałe i tak zostaną usunięte.
func removeImages(ctx context.Context, source Source, refs []string) error {
	var errs []error
	for _, ref := range refs {
		if err := source.RemoveImage(ctx, ref); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", ref, err))
		}
	}
	return errors.Join(errs...)
}

// imageName to nazwa obrazu dla użytkownika, a gdy jej nie ma, krótkie ID.
func imageName(img docker.Image) string {
	if name := img.Ref(); name != "sha256:"+img.ID {
		return name
	}
	return shortID(img.ID)
}
