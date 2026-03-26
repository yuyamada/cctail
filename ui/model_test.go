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

func TestDownAtBottomEnablesFollow(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleAssistant, "hello"))
	// Disable follow via ↑.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = updated.(ui.Model)
	if m.FollowMode() {
		t.Fatal("follow should be off after ↑")
	}
	// Press G to go to bottom — should re-enable follow.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("G")})
	m = updated.(ui.Model)
	if !m.FollowMode() {
		t.Error("G should re-enable follow mode")
	}
	// Disable again, then press j at last line — should re-enable.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = updated.(ui.Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("G")})
	m = updated.(ui.Model)
	// Now at bottom with follow on; disable follow manually for test.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = updated.(ui.Model)
	// Go back to last line with j
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("G")})
	m = updated.(ui.Model)
	m2 := m
	// Press j once more while already at bottom
	updated, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m2 = updated.(ui.Model)
	if !m2.FollowMode() {
		t.Error("j at bottom should enable follow mode")
	}
}

func TestFKeyNoLongerTogglesFollow(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	// Follow is on by default; pressing f should NOT toggle it off.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	m2 := updated.(ui.Model)
	if !m2.FollowMode() {
		t.Error("f key should no longer toggle follow mode")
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
	updated, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 0})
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
	updated, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 0})
	m2 := updated.(ui.Model)
	view2 := m2.View()

	if !strings.Contains(view2, "⎿") || !strings.Contains(view2, "some content") {
		t.Error("first click should expand tool and show ⎿ with output content")
	}

	// Click again to collapse
	updated, _ = m2.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 0})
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

	// Tab from last block should stay at last (no wrap).
	updated, _ = m3.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("J")})
	m4 := updated.(ui.Model)
	if m4.FocusedID() != "t2" {
		t.Errorf("Tab at last block should stay at t2, got %q", m4.FocusedID())
	}
}

func TestOKeyTogglesExpandedOnFocused(t *testing.T) {
	// Use a 5-line result so expanded (all lines) vs collapsed (3-line preview) is distinguishable.
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	msg := session.Message{
		UUID: "t1",
		Role: session.RoleAssistant,
		Blocks: []session.Block{
			session.ToolCall{
				ID:     "t1",
				Name:   "Read",
				Input:  json.RawMessage(`{"file_path":"foo.go"}`),
				Result: &session.ToolResult{Content: "line1\nline2\nline3\nline4\nline5", IsError: false},
			},
		},
	}
	m.AddMessage(msg)

	// J to focus first block.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("J")})
	m2 := updated.(ui.Model)

	// o should expand: all 5 lines visible, "line4"/"line5" appear.
	updated, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("o")})
	m3 := updated.(ui.Model)
	if !strings.Contains(m3.View(), "line4") || !strings.Contains(m3.View(), "line5") {
		t.Error("o on focused block should expand it and show all output lines")
	}

	// o again should collapse: preview shows only 3 lines, "line4"/"line5" gone.
	updated, _ = m3.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("o")})
	m4 := updated.(ui.Model)
	if strings.Contains(m4.View(), "line4") || strings.Contains(m4.View(), "line5") {
		t.Error("second o should collapse the block, hiding lines beyond preview window")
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
	// Use a 5-line result so expanded vs collapsed is distinguishable.
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	msg := session.Message{
		UUID: "t1",
		Role: session.RoleAssistant,
		Blocks: []session.Block{
			session.ToolCall{
				ID:     "t1",
				Name:   "Read",
				Input:  json.RawMessage(`{"file_path":"foo.go"}`),
				Result: &session.ToolResult{Content: "line1\nline2\nline3\nline4\nline5", IsError: false},
			},
		},
	}
	m.AddMessage(msg)

	// Expand via mouse click; expanded shows all 5 lines.
	updated, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 0})
	m2 := updated.(ui.Model)
	if !strings.Contains(m2.View(), "line4") || !strings.Contains(m2.View(), "line5") {
		t.Fatal("setup: expected expanded block showing all lines")
	}

	// C key should collapse all; preview shows only 3 lines.
	updated, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("C")})
	m3 := updated.(ui.Model)
	if strings.Contains(m3.View(), "line4") || strings.Contains(m3.View(), "line5") {
		t.Error("C key should collapse all expanded blocks")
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

func TestCursorFooterShowsMode(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleAssistant, "hello"))
	// In block mode (default), footer should show BLOCK indicator.
	if !strings.Contains(m.View(), "BLOCK") {
		t.Error("footer should show BLOCK mode indicator by default")
	}
	// L: and C: should NOT be shown in block mode.
	if strings.Contains(m.View(), "L:") {
		t.Error("footer should not show cursor position in block mode")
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

func TestTextModeToggle(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeToolMsg("t1", "Read"))
	m.AddMessage(makeToolMsg("t2", "Bash"))

	// Initially in block mode.
	if m.TextMode() {
		t.Fatal("should start in block mode")
	}

	// Move to first block.
	m = sendKey(m, "j")
	if m.FocusedID() != "t1" {
		t.Fatalf("expected focus on t1, got %q", m.FocusedID())
	}

	// Press o to enter text mode (expands block).
	m = sendKey(m, "o")
	if !m.TextMode() {
		t.Error("o should enter text mode")
	}
	view := m.View()
	if !strings.Contains(view, "TEXT") {
		t.Error("footer should show TEXT in text mode")
	}

	// Press o again to collapse and return to block mode.
	m = sendKey(m, "o")
	if m.TextMode() {
		t.Error("second o should return to block mode")
	}
	view = m.View()
	if !strings.Contains(view, "BLOCK") {
		t.Error("footer should show BLOCK after exiting text mode")
	}
}

func TestTextModeEscapeExitsWithoutCollapse(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeToolMsg("t1", "Read"))

	// Focus and enter text mode.
	m = sendKey(m, "j")
	m = sendKey(m, "o")
	if !m.TextMode() {
		t.Fatal("should be in text mode after o")
	}

	// Escape should exit text mode but keep focus.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	m = updated.(ui.Model)
	if m.TextMode() {
		t.Error("Escape should exit text mode")
	}
	if m.FocusedID() != "t1" {
		t.Errorf("focus should remain on t1 after Escape, got %q", m.FocusedID())
	}
}

func TestBlockModeNoTextCursor(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleAssistant, "hello world"))

	// In block mode, the reverse-video cursor marker should not appear.
	view := m.View()
	if strings.Contains(view, "\x1b[7m") {
		t.Error("block mode should not render text cursor (reverse video)")
	}
}

func TestMouseIgnoresNonToolLine(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	msg := makeMsg(session.RoleUser, "hello")
	m.AddMessage(msg)
	view1 := m.View()

	// Click at Y=1 (which maps to the text line, not a tool)
	// This should be a no-op and not panic
	updated, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 1})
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

func TestSearchModeFooter(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleAssistant, "hello world"))

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m2 := updated.(ui.Model)
	view := m2.View()
	if !strings.Contains(view, "Enter:search") || !strings.Contains(view, "Esc:clear") {
		t.Errorf("search mode footer should show 'Enter:search' and 'Esc:clear', got footer in:\n%s", view)
	}
}

func TestSearchActiveFooter(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleAssistant, "hello world\nhello again"))

	m = sendKey(m, "/")
	for _, ch := range "hello" {
		m = sendRune(m, ch)
	}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(ui.Model)

	view := m.View()
	if !strings.Contains(view, "/hello") {
		t.Errorf("active search footer should show '/hello', got:\n%s", view)
	}
	if !strings.Contains(view, "n:next") || !strings.Contains(view, "N:prev") {
		t.Errorf("active search footer should show 'n:next' and 'N:prev', got:\n%s", view)
	}
}

func TestSearchEscapeRestoresFooter(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleAssistant, "hello world"))

	m = sendKey(m, "/")
	for _, ch := range "hello" {
		m = sendRune(m, ch)
	}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	m = updated.(ui.Model)

	view := m.View()
	if strings.Contains(view, "n:next") || strings.Contains(view, "Enter:search") {
		t.Errorf("escape should clear search state and restore normal footer, got:\n%s", view)
	}
	if !strings.Contains(view, "BLOCK") {
		t.Errorf("normal footer should contain BLOCK mode indicator, got:\n%s", view)
	}
}

func TestSearchDisablesFollowMode(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	if !m.FollowMode() {
		t.Fatal("follow mode should be on initially")
	}
	m = sendKey(m, "/")
	if m.FollowMode() {
		t.Error("pressing / should disable follow mode")
	}
}

func TestSearchNoMatchFooter(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleAssistant, "hello world"))

	m = sendKey(m, "/")
	for _, ch := range "xyz" {
		m = sendRune(m, ch)
	}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(ui.Model)

	view := m.View()
	if !strings.Contains(view, "no match") {
		t.Errorf("footer should show 'no match' for unmatched query, got:\n%s", view)
	}
}

// sendKey sends a single key string (e.g. "/", "n", "N") to the model.
func sendKey(m ui.Model, key string) ui.Model {
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	return updated.(ui.Model)
}

// sendRune sends a single rune to the model.
func sendRune(m ui.Model, r rune) ui.Model {
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	return updated.(ui.Model)
}

func sendArrowDown(m ui.Model) ui.Model {
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	return updated.(ui.Model)
}

func sendArrowUp(m ui.Model) ui.Model {
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyUp})
	return updated.(ui.Model)
}

func TestSearchModeGlobalKeysPassthrough(t *testing.T) {
	// In search mode, keys like q, s, S, [, ] should be appended to the
	// search query rather than triggering quit or session navigation.
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleAssistant, "hello world"))

	m = sendKey(m, "/")

	for _, key := range []string{"q", "s", "S", "[", "]"} {
		m = sendKey(m, key)
	}

	view := m.View()
	// The search bar should show the typed characters.
	if !strings.Contains(view, "/qsS[]") {
		t.Errorf("search mode should accept q, s, S, [, ] as input, got view:\n%s", view)
	}
	// Should still be in search mode (Enter/Esc hints visible).
	if !strings.Contains(view, "Enter:search") {
		t.Errorf("should still be in search mode, got view:\n%s", view)
	}
}

func TestArrowDownScrollsViewport(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	// Add enough content to make viewport scrollable.
	m.AddMessage(makeMsg(session.RoleAssistant, strings.Repeat("line\n", 50)))
	m.AddMessage(makeMsg(session.RoleUser, "short"))

	// Focus first block with j.
	m = sendKey(m, "j")
	focusBefore := m.FocusedID()
	offsetBefore := m.ViewportYOffset()

	// Arrow down scrolls viewport; focus stays if block is still visible.
	m = sendArrowDown(m)
	if m.FocusedID() != focusBefore {
		t.Errorf("arrow down should keep focus when block is visible: got %q, want %q", m.FocusedID(), focusBefore)
	}
	if m.ViewportYOffset() <= offsetBefore {
		t.Errorf("arrow down should scroll viewport down: offset %d should be > %d", m.ViewportYOffset(), offsetBefore)
	}
}

func TestArrowUpScrollsViewport(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleAssistant, strings.Repeat("line\n", 50)))

	// Scroll down first so we have room to scroll up.
	m = sendKey(m, "j")
	m = sendKey(m, "G") // go to bottom
	focusBefore := m.FocusedID()

	offsetBefore := m.ViewportYOffset()

	// Arrow up scrolls viewport; focus stays if block is still visible.
	m = sendArrowUp(m)
	if m.FocusedID() != focusBefore {
		t.Errorf("arrow up should keep focus when block is visible: got %q, want %q", m.FocusedID(), focusBefore)
	}
	if m.ViewportYOffset() >= offsetBefore {
		t.Errorf("arrow up should scroll viewport up: offset %d should be < %d", m.ViewportYOffset(), offsetBefore)
	}
}

func TestArrowDownClampsFocusWhenBlockScrollsOff(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 4})
	// First message: short (1 line) — will be focused and then scrolled off.
	m.AddMessage(session.Message{UUID: "m1", Role: session.RoleAssistant, Blocks: []session.Block{session.TextBlock{Text: "first"}}})
	// Second message: tall enough to fill viewport after scroll.
	m.AddMessage(session.Message{UUID: "m2", Role: session.RoleUser, Blocks: []session.Block{session.TextBlock{Text: strings.Repeat("line\n", 20)}}})

	// Focus first block.
	m = sendKey(m, "j")
	if m.FocusedID() == "" {
		t.Fatal("should have focus after j")
	}
	firstFocus := m.FocusedID()

	// Scroll down repeatedly until the first block is off-screen.
	for i := 0; i < 10; i++ {
		m = sendArrowDown(m)
	}

	// Focus should have moved away from the first block.
	if m.FocusedID() == firstFocus {
		t.Error("focus should clamp to a visible block when the original block scrolls off-screen")
	}
}

func TestJKeyStillMovesFocusInBlockMode(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(session.Message{UUID: "m1", Role: session.RoleAssistant, Blocks: []session.Block{session.TextBlock{Text: "first"}}})
	m.AddMessage(session.Message{UUID: "m2", Role: session.RoleUser, Blocks: []session.Block{session.TextBlock{Text: "second"}}})

	m = sendKey(m, "j")
	first := m.FocusedID()
	m = sendKey(m, "j")
	second := m.FocusedID()
	if first == second {
		t.Error("j should move focus to the next block")
	}
}

func TestArrowUpDisablesFollowMode(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleUser, strings.Repeat("line\n", 50)))
	if !m.FollowMode() {
		t.Fatal("should start with follow mode on")
	}
	m = sendArrowUp(m)
	if m.FollowMode() {
		t.Error("arrow up should disable follow mode")
	}
}

func TestTextModeArrowDownScrollsViewport(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeToolMsg("t1", "Read"))
	// Focus and enter text mode.
	m = sendKey(m, "j")
	m = sendKey(m, "o")
	if !m.TextMode() {
		t.Fatal("should be in text mode")
	}
	cursorBefore := m.CursorLine()

	m = sendArrowDown(m)
	if m.CursorLine() != cursorBefore {
		t.Errorf("arrow down in text mode should not move cursor: got %d, want %d", m.CursorLine(), cursorBefore)
	}
}

func TestTextModeArrowUpScrollsViewport(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(session.Message{
		UUID: "t1",
		Role: session.RoleAssistant,
		Blocks: []session.Block{
			session.ToolCall{
				ID:     "t1",
				Name:   "Read",
				Input:  json.RawMessage(`{"file_path":"foo.go"}`),
				Result: &session.ToolResult{Content: strings.Repeat("line\n", 50), IsError: false},
			},
		},
	})
	// Focus and enter text mode.
	m = sendKey(m, "j")
	m = sendKey(m, "o")
	if !m.TextMode() {
		t.Fatal("should be in text mode")
	}

	// Scroll down first so we have room to scroll up.
	m = sendArrowDown(m)
	cursorBefore := m.CursorLine()
	offsetBefore := m.ViewportYOffset()
	if offsetBefore == 0 {
		t.Fatal("setup: arrow down should have scrolled viewport; need more content")
	}

	m = sendArrowUp(m)
	if m.CursorLine() != cursorBefore {
		t.Errorf("arrow up in text mode should not move cursor: got %d, want %d", m.CursorLine(), cursorBefore)
	}
	if m.ViewportYOffset() >= offsetBefore {
		t.Errorf("arrow up should scroll viewport up: offset %d should be < %d", m.ViewportYOffset(), offsetBefore)
	}
}
