package tui

import (
	"context"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

// livePage to wspólna część przewijanych widoków, które same się odświeżają.
type livePage struct {
	keys     detailsKeyMap
	viewport viewport.Model
	ctx      context.Context // żyje tak długo jak widok
	cancel   context.CancelFunc
}

func newLivePage(keys detailsKeyMap) livePage {
	ctx, cancel := context.WithCancel(context.Background())
	return livePage{keys: keys, viewport: newViewport(keys.Scroll), ctx: ctx, cancel: cancel}
}

func (l *livePage) close()                { l.cancel() }
func (l *livePage) helpKeys() help.KeyMap { return l.keys }
func (l *livePage) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	return scrollViewport(&l.viewport, l.keys.Scroll, msg)
}

// wait czeka przed kolejnym zapytaniem; zamknięcie widoku przerywa czekanie.
func (l *livePage) wait(delay time.Duration) {
	select {
	case <-time.After(delay):
	case <-l.ctx.Done():
	}
}

func (l *livePage) resize(width, height int) {
	l.viewport.SetWidth(width)
	l.viewport.SetHeight(height)
}

// setLines podmienia treść, nie ruszając przewinięcia.
func (l *livePage) setLines(lines []string) {
	offset := l.viewport.YOffset()
	l.viewport.SetContentLines(lines)
	l.viewport.SetYOffset(offset)
}
