package ui_test

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/yuyamada/cctail/session"
	"github.com/yuyamada/cctail/ui"
)

func makeMsg(role session.Role, text string) session.Message {
	return session.Message{
		UUID:  "u1",
		Role:  role,
		Blocks: []session.Block{session.TextBlock{Text: text}},
	}
}

func TestFollowModeDefault(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	if !m.FollowMode() {
		t.Error("follow mode should be on by default")
	}
}

func TestScrollUpDisablesFollow(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleUser, strings.Repeat("line\n", 50)))
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	m2 := updated.(ui.Model)
	if m2.FollowMode() {
		t.Error("scrolling up should disable follow mode")
	}
}

func TestFollowToggle(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	// Disable follow first.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	m = updated.(ui.Model)
	// Re-enable with f.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	m = updated.(ui.Model)
	if !m.FollowMode() {
		t.Error("f key should re-enable follow mode")
	}
}
