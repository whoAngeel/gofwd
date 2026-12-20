package tui

import "charm.land/bubbles/v2/key"

// keyMap holds the key bindings of the main screen.
type keyMap struct {
	Prev        key.Binding
	Next        key.Binding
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
		Forward:     key.NewBinding(key.WithKeys("u")),
		Close:       key.NewBinding(key.WithKeys("d")),
		Open:        key.NewBinding(key.WithKeys("o")),
		Restore:     key.NewBinding(key.WithKeys("r")),
		AutoRestore: key.NewBinding(key.WithKeys("w")),
		Scan:        key.NewBinding(key.WithKeys("s")),
		Profiles:    key.NewBinding(key.WithKeys("p")),
		RenameAlias: key.NewBinding(key.WithKeys("a")),
		Forget:      key.NewBinding(key.WithKeys("x")),
		Mark:        key.NewBinding(key.WithKeys("space", " ")),
		SaveProfile: key.NewBinding(key.WithKeys("P", "shift+p")),
		Copy:        key.NewBinding(key.WithKeys("y")),
		Filter:      key.NewBinding(key.WithKeys("/")),
		Help:        key.NewBinding(key.WithKeys("?")),
		Quit:        key.NewBinding(key.WithKeys("q", "ctrl+c")),
	}
}
