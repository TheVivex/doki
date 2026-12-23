package docker

import (
	"bytes"
	"context"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"
)

// maxLineBytes ogranicza bufor na wypadek logów bez znaków nowej linii.
const maxLineBytes = 64 * 1024

// LogLine to jedna linia logów.
type LogLine struct {
	Time time.Time // kiedy Docker odebrał linię od kontenera
	Text string
	// Container to nazwa kontenera, wypełniana tylko w logach całego projektu.
	Container string
}

// FollowLogs wysyła do lines ostatnie tail linii logów kontenera, a potem nowe
// na bieżąco. Blokuje do końca strumienia lub anulowania ctx.
func (c *Client) FollowLogs(ctx context.Context, id string, tail int, lines chan<- LogLine) error {
	return c.readLogs(ctx, id, logOptions(tail, true), lines)
}

// logOptions wybiera ostatnie tail linii; ujemne tail oznacza wszystkie.
func logOptions(tail int, follow bool) client.ContainerLogsOptions {
	options := client.ContainerLogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Follow:     follow,
		Timestamps: true,
	}
	if tail >= 0 {
		options.Tail = strconv.Itoa(tail)
	}
	return options
}

func (c *Client) readLogs(ctx context.Context, id string, options client.ContainerLogsOptions, lines chan<- LogLine) error {
	info, err := c.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return err
	}
	stream, err := c.api.ContainerLogs(ctx, id, options)
	if err != nil {
		return err
	}
	defer stream.Close()

	// Osobne bufory, żeby niedokończone linie stdout i stderr się nie mieszały.
	tty := info.Container.Config != nil && info.Container.Config.Tty
	stdout := &lineWriter{ctx: ctx, lines: lines, raw: tty}
	stderr := &lineWriter{ctx: ctx, lines: lines, raw: tty}
	if tty {
		_, err = io.Copy(stdout, stream) // z TTY strumień jest surowy
	} else {
		_, err = stdcopy.StdCopy(stdout, stderr, stream)
	}
	stdout.flush()
	stderr.flush()
	return err
}

// lineWriter dzieli zapisywane dane na linie i wysyła je do kanału.
type lineWriter struct {
	ctx   context.Context
	lines chan<- LogLine
	// raw oznacza strumień TTY, w którym czas stoi na początku każdej linii.
	// Bez TTY stoi na początku każdej ramki, a StdCopy zapisuje ramki
	// pojedynczo. Bardzo długa linia przychodzi w kilku ramkach.
	raw  bool
	time time.Time
	buf  []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	data := p
	if !w.raw {
		t, rest := cutTime(p)
		if len(w.buf) == 0 {
			w.time = t
		}
		data = rest
	}
	w.buf = append(w.buf, data...)
	for {
		end, next := bytes.IndexByte(w.buf, '\n'), 0
		switch {
		case end >= 0 && end <= maxLineBytes:
			next = end + 1
		case len(w.buf) > maxLineBytes:
			end, next = maxLineBytes, maxLineBytes
		default:
			return len(p), nil
		}
		if err := w.send(w.buf[:end]); err != nil {
			return 0, err
		}
		w.buf = w.buf[next:]
	}
}

// flush wysyła ostatnią linię, jeśli nie kończył jej znak nowej linii.
func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		_ = w.send(w.buf)
		w.buf = nil
	}
}

func (w *lineWriter) send(line []byte) error {
	if w.raw {
		if t, rest := cutTime(line); !t.IsZero() {
			w.time, line = t, rest
		}
	}
	select {
	case w.lines <- LogLine{Time: w.time, Text: cleanLine(string(line))}:
		return nil
	case <-w.ctx.Done():
		return w.ctx.Err()
	}
}

// cutTime oddziela czas dopisany przez Dockera od reszty danych. Gdy go nie ma,
// zwraca czas zerowy i niezmienione dane.
func cutTime(p []byte) (time.Time, []byte) {
	prefix, rest, ok := bytes.Cut(p, []byte(" "))
	if !ok {
		return time.Time{}, p
	}
	t, err := time.Parse(time.RFC3339Nano, string(prefix))
	if err != nil {
		return time.Time{}, p
	}
	return t, rest
}

// cleanLine usuwa z linii wszystko, co mogłoby zepsuć ekran: sekwencje
// sterujące terminala i znaki kontrolne.
func cleanLine(s string) string {
	s = strings.TrimRight(ansi.Strip(strings.ToValidUTF8(s, "\uFFFD")), "\r")
	// Paski postępu nadpisują linię po \r; zostaje ostatnia wersja.
	s = s[strings.LastIndexByte(s, '\r')+1:]
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}
