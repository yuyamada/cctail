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
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m2 := updated.(ui.Model)
	if m2.FollowMode() {
		t.Error("scrolling up should disable follow mode")
	}
}

func TestFollowToggle(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	// Disable follow first via ↑.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyUp})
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

	// After collapsing, [-] affordance should be gone (collapsed preview still shows ⎿).
	if strings.Contains(view3, "[-]") {
		t.Error("second click should collapse tool and remove [-] expanded affordance")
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

func makeToolMsg(id, name string) session.Message {
	return session.Message{
		UUID: id,
		Role: session.RoleAssistant,
		Blocks: []session.Block{
			session.ToolCall{
				ID:     id,
				Name:   name,
				Input:  json.RawMessage(`{"file_path":"foo.go"}`),
				Result: &session.ToolResult{Content: "output", IsError: false},
			},
		},
	}
}

func TestTabFocusCyclesBlocks(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeToolMsg("t1", "Read"))
	m.AddMessage(makeToolMsg("t2", "Bash"))

	// First Tab should focus the first block.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("J")})
	m2 := updated.(ui.Model)
	if m2.FocusedID() != "t1" {
		t.Errorf("first Tab should focus t1, got %q", m2.FocusedID())
	}
	if strings.Contains(m2.View(), "[-]") {
		t.Error("after Tab, focused tool should be collapsed (no [-] affordance)")
	}

	// Second Tab should move focus to next block.
	updated, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("J")})
	m3 := updated.(ui.Model)
	if m3.FocusedID() != "t2" {
		t.Errorf("second Tab should focus t2, got %q", m3.FocusedID())
	}

	// Tab from last block should wrap back to first.
	updated, _ = m3.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("J")})
	m4 := updated.(ui.Model)
	if m4.FocusedID() != "t1" {
		t.Errorf("Tab should wrap from last to first, got %q", m4.FocusedID())
	}
}

func TestEnterTogglesExpandedOnFocused(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeToolMsg("t1", "Read"))

	// Tab to focus first block.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("J")})
	m2 := updated.(ui.Model)

	// Enter should expand it.
	updated, _ = m2.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m3 := updated.(ui.Model)
	if !strings.Contains(m3.View(), "⎿") || !strings.Contains(m3.View(), "output") {
		t.Error("Enter on focused block should expand it and show output")
	}

	// Enter again should collapse (collapsed preview shows ⎿ too, so check [-] is gone).
	updated, _ = m3.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m4 := updated.(ui.Model)
	if strings.Contains(m4.View(), "[-]") {
		t.Error("second Enter should collapse the block ([-] affordance should be gone)")
	}
}

func TestShiftTabFromNoFocusSelectsLast(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeToolMsg("t1", "Read"))
	m.AddMessage(makeToolMsg("t2", "Bash"))

	// Shift+Tab with no current focus should wrap to the last block.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("K")})
	m2 := updated.(ui.Model)
	if m2.FocusedID() != "t2" {
		t.Errorf("Shift+Tab from no focus should select last block t2, got %q", m2.FocusedID())
	}
}

func TestCollapseAllKey(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeToolMsg("t1", "Read"))

	// Expand via mouse click.
	updated, _ := m.Update(tea.MouseMsg{Type: tea.MouseLeft, X: 0, Y: 0})
	m2 := updated.(ui.Model)
	if !strings.Contains(m2.View(), "[-]") {
		t.Fatal("setup: expected expanded block with [-] affordance")
	}

	// C key should collapse all.
	updated, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("C")})
	m3 := updated.(ui.Model)
	if strings.Contains(m3.View(), "[-]") {
		t.Error("C key should collapse all expanded blocks ([-] affordance should be gone)")
	}
}

func TestScrollSnapsFocusToViewport(t *testing.T) {
	// Set up a viewport that is 5 lines tall (height=7 → viewport=5).
	m := ui.NewModel(ui.Config{Width: 80, Height: 7})

	// Add enough text to push t1 off-screen when we scroll down.
	// Each text message is 1 line; tool messages are also 1 line when collapsed.
	for i := 0; i < 6; i++ {
		m.AddMessage(makeMsg(session.RoleAssistant, "filler line"))
	}
	m.AddMessage(makeToolMsg("t1", "Read"))

	// Focus t1 using K (wraps to last block from no-focus).
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("K")})
	m2 := updated.(ui.Model)
	if m2.FocusedID() != "t1" {
		t.Fatalf("expected focus on t1, got %q", m2.FocusedID())
	}

	// Scroll up so t1 goes off-screen. g goes to top.
	updated, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	m3 := updated.(ui.Model)

	// t1 is now off-screen; focus should have snapped to a visible block (or cleared).
	// It should NOT still be t1.
	if m3.FocusedID() == "t1" {
		t.Error("focus should have snapped away from t1 when it scrolled off-screen")
	}
}

func TestCursorFooterShowsPosition(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleAssistant, "hello"))
	// Cursor is always active; footer should always show L: and C: position.
	if !strings.Contains(m.View(), "L:") || !strings.Contains(m.View(), "C:") {
		t.Error("footer should always show cursor position L: and C:")
	}
}

func TestCursorMovesBlockFocus(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeToolMsg("t1", "Read"))
	m.AddMessage(makeToolMsg("t2", "Bash"))

	// Move down to t2 then back up to t1 to trigger focusedID update.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m2 := updated.(ui.Model)
	updated, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	m3 := updated.(ui.Model)

	if m3.FocusedID() != "t1" {
		t.Errorf("cursor on t1 line should set focusedID=t1, got %q", m3.FocusedID())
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
