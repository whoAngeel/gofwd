package tui

import "charm.land/bubbles/v2/key"

// keyMap holds the key bindings of the main screen.
type keyMap struct {
	Prev        key.Binding
	Next        key.Binding
	Nav         key.Binding // help-only: shows both directions as one entry
	Forward     key.Binding
	Close       key.Binding
	Open        key.Binding
	Restore     key.Binding
	AutoRestore key.Binding
	Scan        key.Binding
	Profiles    key.Binding
	RenameAlias key.Binding
	Forget      key.Binding
	Mark        key.Binding
	SaveProfile key.Binding
	Copy        key.Binding
	Filter      key.Binding
	Help        key.Binding
	Quit        key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		Prev:        key.NewBinding(key.WithKeys("up", "k")),
		Next:        key.NewBinding(key.WithKeys("down", "j")),
		Nav:         key.NewBinding(key.WithKeys("up", "k", "down", "j"), key.WithHelp("↑/↓ j/k", "navigate")),
		Forward:     key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "up")),
		Close:       key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "down")),
		Open:        key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open browser")),
		Restore:     key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "restore")),
		AutoRestore: key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "auto-restore")),
		Scan:        key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "scan")),
		Profiles:    key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "profiles")),
		RenameAlias: key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "alias")),
		Forget:      key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "forget")),
		Mark:        key.NewBinding(key.WithKeys("space", " "), key.WithHelp("space", "mark")),
		SaveProfile: key.NewBinding(key.WithKeys("P", "shift+p"), key.WithHelp("P", "save profile")),
		Copy:        key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy url")),
		Filter:      key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		Help:        key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Quit:        key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

// helpItem is one entry of the footer.
type helpItem struct{ key, desc string }

// helpItems returns the footer entries: short descriptions for the compact
// footer, explicit ones for the expanded help.
func (k keyMap) helpItems(expanded bool) []helpItem {
	entries := []struct {
		b    key.Binding
		long string
	}{
		{k.Nav, "navigate forwards"},
		{k.Forward, "start tunnel"},
		{k.Close, "stop tunnel"},
		{k.Open, "open in browser"},
		{k.Restore, "restore tunnels"},
		{k.AutoRestore, "toggle auto-restore"},
		{k.Scan, "scan host for ports"},
		{k.Profiles, "saved profiles"},
		{k.RenameAlias, "rename alias"},
		{k.Forget, "forget forward"},
		{k.Mark, "mark forward"},
		{k.SaveProfile, "save marked as profile"},
		{k.Copy, "copy URL"},
		{k.Filter, "filter forwards"},
		{k.Help, "toggle help"},
		{k.Quit, "quit"},
	}
	items := make([]helpItem, 0, len(entries))
	for _, e := range entries {
		h := e.b.Help()
		desc := h.Desc
		if expanded {
			desc = e.long
		}
		items = append(items, helpItem{key: h.Key, desc: desc})
	}
	return items
}
