package ui_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/yuyamada/cctail/session"
	"github.com/yuyamada/cctail/ui"
)

func makeMsg(role session.Role, text string) session.Message {
	return session.Message{
		UUID:      "u1",
		Timestamp: time.Now(),
		Role:      role,
		Blocks:    []session.Block{session.TextBlock{Text: text}},
	}
}

func makeMsgWithTool(name string) session.Message {
	return session.Message{
		UUID:      "a1",
		Timestamp: time.Now(),
		Role:      session.RoleAssistant,
		Blocks: []session.Block{
			session.ToolCall{
				ID:     "t1",
				Name:   name,
				Input:  json.RawMessage(`{}`),
				Result: &session.ToolResult{Content: "ok"},
			},
		},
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

func TestTabFocusesTool(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsgWithTool("Bash"))
	if m.FocusedToolID() != "" {
		t.Error("no tool should be focused initially")
	}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(ui.Model)
	if m.FocusedToolID() != "t1" {
		t.Errorf("Tab should focus first tool, got %q", m.FocusedToolID())
	}
}

func TestEnterExpandsTool(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsgWithTool("Bash"))
	// Focus the tool.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(ui.Model)
	// Expand it.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(ui.Model)
	if !m.IsToolExpanded("t1") {
		t.Error("Enter should expand the focused tool call")
	}
}
