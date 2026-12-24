package tui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
)

type keyMap struct {
	Table   table.KeyMap
	Menu    key.Binding
	Details key.Binding
	Logs    key.Binding
	Shell   key.Binding
	Toggle  key.Binding
	Restart key.Binding
	Delete  key.Binding
	Prune   key.Binding // tylko na liście obrazów
	Create  key.Binding // tylko na liście obrazów
	Edit    key.Binding // tylko na liście projektów Compose
	Refresh key.Binding
	Back    key.Binding // tylko w widokach otwartych z listy
	Help    key.Binding
	Quit    key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		// Własny zestaw zamiast domyślnego, który zajmuje wiele liter (b, d, f, u...).
		Table: table.KeyMap{
			LineUp:     key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "w górę")),
			LineDown:   key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "w dół")),
			PageUp:     key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup", "strona w górę")),
			PageDown:   key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("pgdn", "strona w dół")),
			GotoTop:    key.NewBinding(key.WithKeys("home", "g"), key.WithHelp("g", "początek")),
			GotoBottom: key.NewBinding(key.WithKeys("end", "G"), key.WithHelp("G", "koniec")),
		},
		Menu:    key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "widoki")),
		Details: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "opis")),
		Back:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "wróć")),
		Logs:    key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "logi")),
		Shell:   key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "terminal")),
		Toggle:  key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "start/stop")),
		Restart: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "restart")),
		Delete:  key.NewBinding(key.WithKeys("ctrl+d"), key.WithHelp("ctrl+d", "usuń")),
		Prune:   key.NewBinding(key.WithKeys("ctrl+a"), key.WithHelp("ctrl+a", "usuń nieużywane obrazy")),
		Create:  key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "nowy kontener")),
		Edit:    key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edytuj")),
		Refresh: key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "odśwież")),
		Help:    key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "pomoc")),
		Quit:    key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "wyjście")),
	}
}

// ShortHelp implementuje help.KeyMap.
func (k keyMap) ShortHelp() []key.Binding {
	// Bez strzałek, usuwania i wyjścia (są w pełnej pomocy), żeby skróty mieściły się w 80 kolumnach.
	k.Shell.SetHelp("i", "sh") // k jest kopią, pełna pomoc zachowuje dłuższy opis
	return []key.Binding{k.Menu, k.Details, k.Logs, k.Shell, k.Toggle, k.Restart, k.Help}
}

// FullHelp implementuje help.KeyMap.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Table.LineUp, k.Table.LineDown, k.Table.PageUp, k.Table.PageDown, k.Table.GotoTop, k.Table.GotoBottom},
		{k.Details, k.Logs, k.Shell, k.Toggle, k.Restart, k.Delete},
		{k.Refresh, k.Menu, k.Help, k.Quit},
	}
}

// logsKeyMap to skróty ekranu logów.
type logsKeyMap struct {
	Scroll table.KeyMap
	Time   key.Binding
	Back   key.Binding
	Help   key.Binding
	Quit   key.Binding
}

func newLogsKeyMap(k keyMap) logsKeyMap {
	return logsKeyMap{
		Scroll: k.Table,
		Time:   key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "czas")),
		Back:   k.Back,
		Help:   k.Help,
		Quit:   k.Quit,
	}
}

// ShortHelp implementuje help.KeyMap.
func (k logsKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Scroll.LineUp, k.Scroll.LineDown, k.Scroll.GotoBottom, k.Time, k.Back, k.Help, k.Quit}
}

// FullHelp implementuje help.KeyMap.
func (k logsKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Scroll.LineUp, k.Scroll.LineDown, k.Scroll.PageUp},
		{k.Scroll.PageDown, k.Scroll.GotoTop, k.Scroll.GotoBottom},
		{k.Time, k.Back},
		{k.Help, k.Quit},
	}
}

// confirmKeyMap to skróty otwartego pytania.
type confirmKeyMap struct {
	Left   key.Binding
	Right  key.Binding
	Choose key.Binding
	Cancel key.Binding
	Quit   key.Binding
}

func newConfirmKeyMap() confirmKeyMap {
	return confirmKeyMap{
		Left:   key.NewBinding(key.WithKeys("left"), key.WithHelp("←", "tak")),
		Right:  key.NewBinding(key.WithKeys("right"), key.WithHelp("→", "nie")),
		Choose: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "zatwierdź")),
		Cancel: key.NewBinding(key.WithKeys("esc", "q"), key.WithHelp("esc", "anuluj")),
		Quit:   key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "wyjście")),
	}
}

// ShortHelp implementuje help.KeyMap.
func (k confirmKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Left, k.Right, k.Choose, k.Cancel, k.Quit}
}

// FullHelp implementuje help.KeyMap.
func (k confirmKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{k.ShortHelp()}
}

// detailsKeyMap to skróty opisu kontenera.
type detailsKeyMap struct {
	Scroll table.KeyMap
	Back   key.Binding
	Help   key.Binding
	Quit   key.Binding
}

func newDetailsKeyMap(k keyMap) detailsKeyMap {
	return detailsKeyMap{Scroll: k.Table, Back: k.Back, Help: k.Help, Quit: k.Quit}
}

// ShortHelp implementuje help.KeyMap.
func (k detailsKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Scroll.LineUp, k.Scroll.LineDown, k.Back, k.Help, k.Quit}
}

// FullHelp implementuje help.KeyMap.
func (k detailsKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Scroll.LineUp, k.Scroll.LineDown, k.Scroll.PageUp},
		{k.Scroll.PageDown, k.Scroll.GotoTop, k.Scroll.GotoBottom},
		{k.Back, k.Help, k.Quit},
	}
}

// imagesKeyMap to skróty listy obrazów.
type imagesKeyMap struct{ keyMap }

func newImagesKeyMap(k keyMap) imagesKeyMap { return imagesKeyMap{k} }

// ShortHelp implementuje help.KeyMap.
func (k imagesKeyMap) ShortHelp() []key.Binding {
	// Bez wyjścia i z krótszym opisem, żeby skróty mieściły się w 80 kolumnach.
	k.Prune.SetHelp("ctrl+a", "usuń nieużywane")
	return []key.Binding{k.Menu, k.Create, k.Delete, k.Prune, k.Help}
}

// FullHelp implementuje help.KeyMap.
func (k imagesKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Table.LineUp, k.Table.LineDown, k.Table.PageUp, k.Table.PageDown, k.Table.GotoTop, k.Table.GotoBottom},
		{k.Create, k.Delete, k.Prune, k.Refresh, k.Menu, k.Help, k.Quit},
	}
}

// menuKeyMap to skróty otwartego menu.
type menuKeyMap struct {
	Prev   key.Binding
	Next   key.Binding
	Choose key.Binding
	Cancel key.Binding
	Quit   key.Binding
}

func newMenuKeyMap() menuKeyMap {
	return menuKeyMap{
		Prev:   key.NewBinding(key.WithKeys("up", "k", "shift+tab"), key.WithHelp("↑", "w górę")),
		Next:   key.NewBinding(key.WithKeys("down", "j", "tab"), key.WithHelp("↓/tab", "w dół")),
		Choose: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "wybierz")),
		Cancel: key.NewBinding(key.WithKeys("esc", "q"), key.WithHelp("esc", "anuluj")),
		Quit:   key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "wyjście")),
	}
}

// ShortHelp implementuje help.KeyMap.
func (k menuKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Prev, k.Next, k.Choose, k.Cancel, k.Quit}
}

// FullHelp implementuje help.KeyMap.
func (k menuKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{k.ShortHelp()}
}

// composeKeyMap to skróty listy projektów Compose.
type composeKeyMap struct {
	keyMap
	Open    key.Binding
	Summary key.Binding
	Down    key.Binding
	Reset   key.Binding // zajmuje skrót odświeżania
}

func newComposeKeyMap(k keyMap) composeKeyMap {
	return composeKeyMap{
		keyMap:  k,
		Open:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "wejdź")),
		Summary: key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "opis")),
		Down:    key.NewBinding(key.WithKeys("ctrl+d"), key.WithHelp("ctrl+d", "down")),
		Reset:   key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "down i up")),
	}
}

// ShortHelp implementuje help.KeyMap.
func (k composeKeyMap) ShortHelp() []key.Binding {
	// Bez down i resetu (są w pełnej pomocy), żeby skróty mieściły się w 80 kolumnach.
	return []key.Binding{k.Open, k.Summary, k.Logs, k.Edit, k.Toggle, k.Restart, k.Help}
}

// FullHelp implementuje help.KeyMap.
func (k composeKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Table.LineUp, k.Table.LineDown, k.Table.PageUp, k.Table.PageDown, k.Table.GotoTop, k.Table.GotoBottom},
		{k.Open, k.Summary, k.Logs, k.Edit, k.Toggle, k.Restart},
		{k.Reset, k.Down, k.Menu, k.Help, k.Quit},
	}
}

// projectContainersKeyMap to skróty kontenerów jednego projektu: te same co
// na pełnej liście i powrót.
type projectContainersKeyMap struct{ keyMap }

// ShortHelp implementuje help.KeyMap.
func (k projectContainersKeyMap) ShortHelp() []key.Binding {
	short := k.keyMap.ShortHelp()
	short[0] = k.Back // zamiast menu
	return short
}

// FullHelp implementuje help.KeyMap.
func (k projectContainersKeyMap) FullHelp() [][]key.Binding {
	full := k.keyMap.FullHelp()
	full[2] = append([]key.Binding{k.Back}, full[2]...)
	return full
}

// noticeKeyMap to skróty okienka z wiadomością.
type noticeKeyMap struct {
	Close key.Binding
	Quit  key.Binding
}

func newNoticeKeyMap() noticeKeyMap {
	return noticeKeyMap{
		Close: key.NewBinding(key.WithKeys("enter", "esc", "q"), key.WithHelp("enter/esc", "zamknij")),
		Quit:  key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "wyjście")),
	}
}

// ShortHelp implementuje help.KeyMap.
func (k noticeKeyMap) ShortHelp() []key.Binding { return []key.Binding{k.Close, k.Quit} }

// FullHelp implementuje help.KeyMap.
func (k noticeKeyMap) FullHelp() [][]key.Binding { return [][]key.Binding{k.ShortHelp()} }
