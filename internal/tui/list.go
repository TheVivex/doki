package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
)

// column to kolumna listy o stałej szerokości albo o udziale w wolnym miejscu.
type column struct {
	title  string
	fixed  int
	weight int
	// minWidth to szerokość listy, poniżej której kolumna jest ukryta.
	minWidth int
}

// list to tabela zasobów Dockera wraz ze stanem ich pobierania.
type list[T any] struct {
	noun     string // „kontenerów”, „obrazów”: do komunikatów
	columns  []column
	id       func(T) string // rozpoznaje element po odświeżeniu
	row      func(T) table.Row
	table    table.Model
	items    []T
	err      error
	loaded   bool // przyszła już pierwsza odpowiedź
	fetching bool // zapytanie jest w toku
	// selectNext to element do zaznaczenia, gdy pojawi się na liście.
	selectNext string
}

func newList[T any](noun string, keys table.KeyMap, columns []column, id func(T) string, row func(T) table.Row) list[T] {
	return list[T]{
		noun:    noun,
		columns: columns,
		id:      id,
		row:     row,
		table: table.New(
			table.WithFocused(true),
			table.WithKeyMap(keys),
			table.WithStyles(tableStyles()),
		),
	}
}

// set przyjmuje odpowiedź na zapytanie o listę.
func (l *list[T]) set(items []T, err error) {
	l.fetching = false
	l.loaded = true
	l.err = err
	if err == nil {
		l.replace(items)
	}
}

// replace podmienia elementy, zostawiając zaznaczenie na tym samym z nich.
func (l *list[T]) replace(items []T) {
	cursor := max(0, l.table.Cursor())
	if cursor < len(l.items) {
		id := l.id(l.items[cursor])
		if i := slices.IndexFunc(items, func(item T) bool { return l.id(item) == id }); i >= 0 {
			cursor = i
		}
	}
	if l.selectNext != "" {
		if i := slices.IndexFunc(items, func(item T) bool { return l.id(item) == l.selectNext }); i >= 0 {
			cursor = i
			l.selectNext = ""
		}
	}
	l.items = items
	l.updateRows()
	l.table.SetCursor(cursor)
}

// refresh wysyła zapytanie, o ile poprzednie już się zakończyło.
func (l *list[T]) refresh(fetch tea.Cmd) tea.Cmd {
	if l.fetching {
		return nil
	}
	l.fetching = true
	return fetch
}

// ready mówi, czy na ekranie jest aktualna lista, a nie komunikat.
func (l *list[T]) ready() bool { return l.loaded && l.err == nil }

func (l *list[T]) title(name string) string {
	if !l.ready() {
		return " · " + name
	}
	return fmt.Sprintf(" · %s: %d", name, len(l.items))
}

func (l *list[T]) updateRows() {
	rows := make([]table.Row, len(l.items))
	for i, item := range l.items {
		rows[i] = l.row(item)
	}
	l.table.SetRows(rows)
}

// selected zwraca zaznaczony element, o ile lista jest widoczna.
func (l *list[T]) selected() (T, bool) {
	cursor := l.table.Cursor()
	if l.err != nil || cursor < 0 || cursor >= len(l.items) {
		var zero T
		return zero, false
	}
	return l.items[cursor], true
}

func (l *list[T]) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	var cmd tea.Cmd
	l.table, cmd = l.table.Update(msg)
	return cmd
}

// selectRow zaznacza element widoczny w danej linii pod nagłówkiem tabeli.
func (l *list[T]) selectRow(line int) bool {
	if !l.ready() || line < 0 {
		return false
	}
	// Tabela nie zdradza, jak jest przewinięta, więc punktem odniesienia jest
	// zaznaczony wiersz, który poznajemy po kolorach.
	colors, _, _ := strings.Cut(tableStyles().Selected.Render("x"), "x")
	rows := strings.Split(l.table.View(), "\n")[1:]
	current := slices.IndexFunc(rows, func(row string) bool { return strings.HasPrefix(row, colors) })
	item := l.table.Cursor() + line - current
	if current < 0 || line >= len(rows) || item < 0 || item >= len(l.items) {
		return false
	}
	l.table.SetCursor(item)
	return true
}

func (l *list[T]) setSize(width, height int) {
	l.table.SetColumns(tableColumns(l.columns, width))
	l.table.SetWidth(width)
	l.table.SetHeight(height)
}

func (l *list[T]) content(width int) string {
	switch {
	case !l.loaded:
		return "Pobieranie listy " + l.noun + "…"
	case l.err != nil:
		return errorStyle.Width(width).Render("Nie udało się pobrać listy " + l.noun + ": " + l.err.Error())
	case len(l.items) == 0:
		return "Brak " + l.noun + "."
	default:
		return l.table.View()
	}
}

// tableColumns dzieli szerokość między kolumny.
func tableColumns(columns []column, width int) []table.Column {
	free := width
	weights := 0
	for _, c := range columns {
		if width < c.minWidth {
			continue
		}
		free -= tableStyles().Cell.GetHorizontalFrameSize()
		free -= c.fixed
		weights += c.weight
	}
	free = max(0, free)

	out := make([]table.Column, len(columns))
	for i, c := range columns {
		out[i] = table.Column{Title: c.title, Width: c.fixed}
		if width < c.minWidth {
			out[i].Width = 0 // takiej kolumny tabela nie rysuje
			continue
		}
		if c.weight > 0 {
			out[i].Width = free * c.weight / weights
			free -= out[i].Width
			weights -= c.weight
		}
	}
	return out
}

func shortID(id string) string {
	return id[:min(12, len(id))]
}
