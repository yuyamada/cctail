package ui

import "github.com/charmbracelet/bubbles/key"

// KeyMap defines the key bindings for the main viewport.
type KeyMap struct {
	ScrollDown  key.Binding
	ScrollUp    key.Binding
	Top         key.Binding
	Bottom      key.Binding
	FocusNext   key.Binding
	FocusPrev   key.Binding
	Expand      key.Binding
	ExpandFull  key.Binding
	CollapseAll key.Binding
	Session     key.Binding
	Quit        key.Binding
	SearchNext  key.Binding // n — documentation only; dispatched via msg.String()
	SearchPrev  key.Binding // N — documentation only; dispatched via msg.String()
}

// DefaultKeyMap returns the standard key bindings.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		ScrollDown:  key.NewBinding(key.WithKeys("j", "down")),
		ScrollUp:    key.NewBinding(key.WithKeys("k", "up")),
		Top:         key.NewBinding(key.WithKeys("g")),
		Bottom:      key.NewBinding(key.WithKeys("G")),
		FocusNext:   key.NewBinding(key.WithKeys("J")),
		FocusPrev:   key.NewBinding(key.WithKeys("K")),
		Expand:      key.NewBinding(key.WithKeys("o")),
		ExpandFull:  key.NewBinding(key.WithKeys("O")),
		CollapseAll: key.NewBinding(key.WithKeys("C")),
		Session:     key.NewBinding(key.WithKeys("s")),
		Quit:        key.NewBinding(key.WithKeys("q", "ctrl+c")),
		SearchNext:  key.NewBinding(key.WithKeys("n")),
		SearchPrev:  key.NewBinding(key.WithKeys("N")),
	}
}
