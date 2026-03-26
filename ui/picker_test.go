package ui_test

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/yuyamada/cctail/session"
	"github.com/yuyamada/cctail/ui"
)

func TestPickerModelStyles(t *testing.T) {
	sessions := []session.SessionInfo{
		{ShortID: "abc123", MessageCount: 5},
		{ShortID: "def456", MessageCount: 3},
	}
	m := ui.NewPickerModel(sessions, 80, 24)
	d := m.Delegate()

	// Selected title should have background 235 and foreground 15.
	selTitle := d.Styles.SelectedTitle
	if selTitle.GetBackground() != lipgloss.Color("235") {
		t.Errorf("selected title bg = %v, want 235", selTitle.GetBackground())
	}
	if selTitle.GetForeground() != lipgloss.Color("15") {
		t.Errorf("selected title fg = %v, want 15", selTitle.GetForeground())
	}

	// Normal title should have foreground 7.
	normTitle := d.Styles.NormalTitle
	if normTitle.GetForeground() != lipgloss.Color("7") {
		t.Errorf("normal title fg = %v, want 7", normTitle.GetForeground())
	}

	// Normal desc should have foreground 8.
	normDesc := d.Styles.NormalDesc
	if normDesc.GetForeground() != lipgloss.Color("8") {
		t.Errorf("normal desc fg = %v, want 8", normDesc.GetForeground())
	}

	// List title style should have foreground 12 and bold.
	titleStyle := m.List().Styles.Title
	if titleStyle.GetForeground() != lipgloss.Color("12") {
		t.Errorf("list title fg = %v, want 12", titleStyle.GetForeground())
	}
	if !titleStyle.GetBold() {
		t.Error("list title should be bold")
	}
}
