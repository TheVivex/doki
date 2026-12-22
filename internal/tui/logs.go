package tui

import (
	"context"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"doki/internal/docker"
)

const (
	logTail     = 500  // ile ostatnich linii pobrać na start
	maxLogLines = 5000 // ile linii trzymać w pamięci
	logBatch    = 1000 // ile linii najwyżej dodać za jednym razem
	// logDelay zbiera linie w paczki, żeby gadatliwy kontener nie
	// wymuszał rysowania ekranu po każdej z nich.
	logDelay = 50 * time.Millisecond

	logTimeFormat = "2006-01-02 15:04:05.000"
)

// logStream to trwające pobieranie logów jednego kontenera.
type logStream struct {
	lines  chan docker.LogLine
	err    error // wolno czytać dopiero po zamknięciu lines
	cancel context.CancelFunc
}

// logsMsg niesie nowe linie; stream pozwala odrzucić te z zamkniętego widoku.
type logsMsg struct {
	stream *logStream
	lines  []docker.LogLine
	done   bool
}

func openLogStream(source Source, id string) *logStream {
	ctx, cancel := context.WithCancel(context.Background())
	s := &logStream{lines: make(chan docker.LogLine, logBatch), cancel: cancel}
	go func() {
		defer cancel()
		s.err = source.FollowLogs(ctx, id, logTail, s.lines)
		close(s.lines)
	}()
	return s
}

// next czeka na kolejną paczkę linii.
func (s *logStream) next() tea.Cmd {
	return func() tea.Msg {
		line, ok := <-s.lines
		if !ok {
			return logsMsg{stream: s, done: true}
		}
		time.Sleep(logDelay)
		msg := logsMsg{stream: s, lines: []docker.LogLine{line}}
		for len(msg.lines) < logBatch {
			select {
			case line, ok := <-s.lines:
				if !ok {
					msg.done = true
					return msg
				}
				msg.lines = append(msg.lines, line)
			default:
				return msg
			}
		}
		return msg
	}
}

// logsView to ekran logów kontenera.
type logsView struct {
	container docker.Container
	stream    *logStream
	keys      logsKeyMap
	viewport  viewport.Model
	lines     []docker.LogLine // oryginalne linie
	wrapped   []string         // linie zawinięte do szerokości ekranu
	showTime  bool             // pokazuj czas Dockera
	done      bool
}

func newLogsView(source Source, c docker.Container, keys logsKeyMap) *logsView {
	return &logsView{container: c, stream: openLogStream(source, c.ID), keys: keys, viewport: newViewport(keys.Scroll)}
}

func (l *logsView) close()                { l.stream.cancel() }
func (l *logsView) helpKeys() help.KeyMap { return l.keys }

func (l *logsView) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if key.Matches(msg, l.keys.Time) {
		l.rewrap(func() { l.showTime = !l.showTime })
		return nil
	}
	return scrollViewport(&l.viewport, l.keys.Scroll, msg)
}

// handleLogs dopisuje linie i zwraca polecenie czekające na następne.
func (l *logsView) handleLogs(msg logsMsg) tea.Cmd {
	l.append(msg.lines)
	if msg.done {
		l.done = true
		return nil
	}
	return l.stream.next()
}

// append dopisuje linie. Widok podąża za końcem logów, chyba że użytkownik
// przewinął w górę; wtedy oglądany fragment zostaje na miejscu.
func (l *logsView) append(lines []docker.LogLine) {
	follow, offset := l.viewport.AtBottom(), l.viewport.YOffset()

	l.lines = append(l.lines, lines...)
	for _, line := range lines {
		l.wrapped = append(l.wrapped, l.wrap(line)...)
	}
	if extra := len(l.lines) - maxLogLines; extra > 0 {
		dropped := 0
		for _, line := range l.lines[:extra] {
			dropped += len(l.wrap(line))
		}
		l.lines = l.lines[extra:]
		l.wrapped = l.wrapped[dropped:]
		offset -= dropped
	}
	l.show(follow, offset)
}

func (l *logsView) setSize(width, height int) {
	l.rewrap(func() {
		l.viewport.SetWidth(width)
		l.viewport.SetHeight(height)
	})
}

// rewrap wykonuje zmianę wpływającą na zawijanie i zawija linie od nowa.
// Na górze ekranu zostaje ta sama linia, a widok śledzący koniec dalej go śledzi.
func (l *logsView) rewrap(change func()) {
	follow, offset := l.viewport.AtBottom(), l.viewport.YOffset()
	top, rows := 0, 0
	for ; top < len(l.lines); top++ {
		n := len(l.wrap(l.lines[top]))
		if rows+n > offset {
			break
		}
		rows += n
	}

	change()

	l.wrapped = nil
	for i, line := range l.lines {
		if i == top {
			offset = len(l.wrapped)
		}
		l.wrapped = append(l.wrapped, l.wrap(line)...)
	}
	l.show(follow, offset)
}

func (l *logsView) show(follow bool, offset int) {
	l.viewport.SetContentLines(l.wrapped)
	if follow {
		l.viewport.GotoBottom()
	} else {
		l.viewport.SetYOffset(max(0, offset))
	}
}

// wrap dzieli linię na wiersze ekranu. Czas stoi w osobnej kolumnie, więc
// dalsze wiersze tej samej linii są wcięte.
func (l *logsView) wrap(line docker.LogLine) []string {
	width := l.viewport.Width()
	if l.showTime {
		width -= len(logTimeFormat) + 1
	}
	rows := strings.Split(ansi.Hardwrap(line.Text, max(1, width), true), "\n")
	if l.showTime {
		indent := strings.Repeat(" ", len(logTimeFormat)+1)
		stamp := indent
		if !line.Time.IsZero() {
			stamp = logTimeStyle.Render(line.Time.Local().Format(logTimeFormat)) + " "
		}
		for i := range rows {
			if i == 0 {
				rows[i] = stamp + rows[i]
			} else {
				rows[i] = indent + rows[i]
			}
		}
	}
	return rows
}

func (*logsView) name() string { return "Logi" }

func (l *logsView) title() string {
	title := " · logi: " + l.container.Name
	switch {
	case l.done && l.stream.err != nil:
		title += " · błąd: " + l.stream.err.Error()
	case l.done:
		title += " · koniec (kontener zatrzymany)"
	case !l.viewport.AtBottom():
		title += " · przewinięte, G wraca na koniec"
	}
	return title
}

func (l *logsView) content(width int) string {
	switch {
	case len(l.lines) > 0:
		return l.viewport.View()
	case l.done && l.stream.err != nil:
		return errorStyle.Width(width).Render("Nie udało się pobrać logów: " + l.stream.err.Error())
	case l.done:
		return "Kontener nie zapisał żadnych logów."
	default:
		return "Czekam na logi…"
	}
}
