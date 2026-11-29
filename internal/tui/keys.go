package tui

import "github.com/charmbracelet/bubbles/key"

type keyMap struct {
	Up, Down, PageUp, PageDown, Top, Bottom key.Binding
	Expand, Collapse, Toggle, Select        key.Binding
	SelectSafe, SelectNone                  key.Binding
	Clean, ShowEmpty, Rescan, Help, Quit    key.Binding
	ExpandAll, CollapseAll                  key.Binding
}

func newKeys() keyMap {
	return keyMap{
		Up:          key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:        key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		PageUp:      key.NewBinding(key.WithKeys("pgup", "ctrl+u"), key.WithHelp("pgup", "page up")),
		PageDown:    key.NewBinding(key.WithKeys("pgdown", "ctrl+d"), key.WithHelp("pgdn", "page down")),
		Top:         key.NewBinding(key.WithKeys("home", "g"), key.WithHelp("g", "top")),
		Bottom:      key.NewBinding(key.WithKeys("end", "G"), key.WithHelp("G", "bottom")),
		Expand:      key.NewBinding(key.WithKeys("right", "l"), key.WithHelp("→/l", "expand")),
		Collapse:    key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←/h", "collapse")),
		Toggle:      key.NewBinding(key.WithKeys("enter", "tab"), key.WithHelp("enter", "open/close")),
		ExpandAll:   key.NewBinding(key.WithKeys("E"), key.WithHelp("E", "expand all")),
		CollapseAll: key.NewBinding(key.WithKeys("C"), key.WithHelp("C", "collapse all")),
		Select:      key.NewBinding(key.WithKeys(" ", "x"), key.WithHelp("space", "select")),
		SelectSafe:  key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "select all safe")),
		SelectNone:  key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "select none")),
		Clean:       key.NewBinding(key.WithKeys("d", "delete"), key.WithHelp("d", "clean selected")),
		ShowEmpty:   key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "show empty")),
		Rescan:      key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rescan")),
		Help:        key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Quit:        key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Select, k.Toggle, k.SelectSafe, k.Clean, k.Help, k.Quit}
}

func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.PageUp, k.PageDown, k.Top, k.Bottom},
		{k.Expand, k.Collapse, k.Toggle, k.ExpandAll, k.CollapseAll},
		{k.Select, k.SelectSafe, k.SelectNone, k.Clean},
		{k.ShowEmpty, k.Rescan, k.Help, k.Quit},
	}
}
