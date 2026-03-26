package ui

import (
	"fmt"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/yuyamada/cctail/session"
)

var stylePickerFooter = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

// sessionItem adapts SessionInfo to the bubbles/list.Item interface.
type sessionItem struct {
	info session.SessionInfo
}

func (s sessionItem) Title() string { return s.info.ShortID }
func (s sessionItem) Description() string {
	age := s.info.ModTime.Format("2006-01-02 15:04")
	label := ""
	if s.info.Active {
		label = " (active)"
	}
	return fmt.Sprintf("%s%s  %d messages", age, label, s.info.MessageCount)
}
func (s sessionItem) FilterValue() string { return s.info.ShortID }

// PickerModel is a Bubble Tea model for selecting a session.
type PickerModel struct {
	list     list.Model
	delegate list.DefaultDelegate
	chosen   *session.SessionInfo
}

func NewPickerModel(sessions []session.SessionInfo, width, height int) PickerModel {
	items := make([]list.Item, len(sessions))
	for i, s := range sessions {
		items[i] = sessionItem{info: s}
	}
	d := list.NewDefaultDelegate()
	d.Styles.NormalTitle = lipgloss.NewStyle().
		Foreground(lipgloss.Color("7")).
		Padding(0, 0, 0, 2)
	d.Styles.NormalDesc = lipgloss.NewStyle().
		Foreground(lipgloss.Color("8")).
		Padding(0, 0, 0, 2)
	d.Styles.SelectedTitle = lipgloss.NewStyle().
		Foreground(lipgloss.Color("15")).
		Background(lipgloss.Color("235")).
		Bold(true).
		Padding(0, 0, 0, 2)
	d.Styles.SelectedDesc = lipgloss.NewStyle().
		Foreground(lipgloss.Color("246")).
		Background(lipgloss.Color("235")).
		Padding(0, 0, 0, 2)

	l := list.New(items, d, width, height-4)
	l.Title = "cctail — select a session"
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false)

	ls := l.Styles
	ls.Title = lipgloss.NewStyle().
		Foreground(lipgloss.Color("12")).
		Bold(true).
		Padding(0, 1)
	ls.TitleBar = lipgloss.NewStyle().Padding(0, 0, 1, 2)
	l.Styles = ls

	return PickerModel{list: l, delegate: d}
}

func (m PickerModel) Init() tea.Cmd { return nil }

func (m PickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "enter":
			if i, ok := m.list.SelectedItem().(sessionItem); ok {
				info := i.info
				m.chosen = &info
				return m, tea.Quit
			}
		}
	case tea.WindowSizeMsg:
		m.list.SetSize(msg.Width, msg.Height-4)
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m PickerModel) View() string {
	footer := stylePickerFooter.Render("\n  j/k:navigate  Enter:select  q:quit")
	return m.list.View() + footer
}

// List returns the underlying list model for inspection (e.g. in tests).
func (m PickerModel) List() list.Model { return m.list }

// Delegate returns the list delegate for inspection (e.g. in tests).
func (m PickerModel) Delegate() list.DefaultDelegate { return m.delegate }

// Chosen returns the selected session, or nil if none was chosen.
func (m PickerModel) Chosen() *session.SessionInfo { return m.chosen }

// RunPicker runs the interactive picker and returns the selected session.
// Returns nil if the user quit without selecting.
func RunPicker(sessions []session.SessionInfo) (*session.SessionInfo, error) {
	if len(sessions) == 0 {
		return nil, fmt.Errorf("no sessions to select from")
	}
	m := NewPickerModel(sessions, 80, 24)
	p := tea.NewProgram(m, tea.WithAltScreen())
	final, err := p.Run()
	if err != nil {
		return nil, err
	}
	pm, ok := final.(PickerModel)
	if !ok {
		return nil, fmt.Errorf("unexpected model type: %T", final)
	}
	return pm.Chosen(), nil
}
