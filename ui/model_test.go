package ui_test

import (
	"encoding/json"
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


func TestMouseClickExpandsTool(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	msg := session.Message{
		UUID: "u1",
		Role: session.RoleAssistant,
		Blocks: []session.Block{
			session.ToolCall{
				ID:    "t1",
				Name:  "Read",
				Input: json.RawMessage(`{"file_path":"foo.go"}`),
				Result: &session.ToolResult{
					Content: "some content",
					IsError: false,
				},
			},
		},
	}
	m.AddMessage(msg)
	view1 := m.View()

	// Click at Y=0 (tool is on the first viewport row; no header row)
	updated, _ := m.Update(tea.MouseMsg{Type: tea.MouseLeft, X: 0, Y: 0})
	m2 := updated.(ui.Model)
	view2 := m2.View()

	// After expanding, the view should contain ⎿ and the output content.
	if !strings.Contains(view2, "⎿") || !strings.Contains(view2, "some content") {
		t.Error("expected expanded tool output to contain '⎿' and 'some content', but did not find it")
		t.Logf("view before click:\n%s\n", view1)
		t.Logf("view after click:\n%s\n", view2)
	}
}

func TestMouseClickCollapses(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	msg := session.Message{
		UUID: "u1",
		Role: session.RoleAssistant,
		Blocks: []session.Block{
			session.ToolCall{
				ID:    "t1",
				Name:  "Read",
				Input: json.RawMessage(`{"file_path":"foo.go"}`),
				Result: &session.ToolResult{
					Content: "some content",
					IsError: false,
				},
			},
		},
	}
	m.AddMessage(msg)

	// Click once to expand
	updated, _ := m.Update(tea.MouseMsg{Type: tea.MouseLeft, X: 0, Y: 0})
	m2 := updated.(ui.Model)
	view2 := m2.View()

	if !strings.Contains(view2, "⎿") || !strings.Contains(view2, "some content") {
		t.Error("first click should expand tool and show ⎿ with output content")
	}

	// Click again to collapse
	updated, _ = m2.Update(tea.MouseMsg{Type: tea.MouseLeft, X: 0, Y: 0})
	m3 := updated.(ui.Model)
	view3 := m3.View()

	// After collapsing, ⎿ should be gone
	if strings.Contains(view3, "⎿") {
		t.Error("second click should collapse tool and remove ⎿ expanded content")
		t.Logf("view after second click:\n%s\n", view3)
	}
}

// TestLoadMessagesMatchesIncrementalAdd verifies that LoadMessages (bulk) and
// repeated AddMessage (incremental) produce identical viewport content.
func TestLoadMessagesMatchesIncrementalAdd(t *testing.T) {
	msgs := []session.Message{
		makeMsg(session.RoleUser, "first"),
		makeMsg(session.RoleAssistant, "second"),
		makeMsg(session.RoleUser, "third"),
	}

	bulk := ui.NewModel(ui.Config{Width: 80, Height: 24})
	bulk.LoadMessages(msgs)

	incr := ui.NewModel(ui.Config{Width: 80, Height: 24})
	for _, msg := range msgs {
		incr.AddMessage(msg)
	}

	if bulk.View() != incr.View() {
		t.Error("LoadMessages and AddMessage should produce identical viewport content")
		t.Logf("bulk:\n%s\n", bulk.View())
		t.Logf("incremental:\n%s\n", incr.View())
	}
}

func TestMouseIgnoresNonToolLine(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	msg := makeMsg(session.RoleUser, "hello")
	m.AddMessage(msg)
	view1 := m.View()

	// Click at Y=1 (which maps to the text line, not a tool)
	// This should be a no-op and not panic
	updated, _ := m.Update(tea.MouseMsg{Type: tea.MouseLeft, X: 0, Y: 1})
	m2 := updated.(ui.Model)
	view2 := m2.View()

	// View should still render "hello" and not change
	if !strings.Contains(view2, "hello") {
		t.Error("user message should still be rendered after clicking on non-tool line")
	}
	if view1 != view2 {
		t.Error("clicking on a non-tool line should be a no-op")
		t.Logf("view before click:\n%s\n", view1)
		t.Logf("view after click:\n%s\n", view2)
	}
}
