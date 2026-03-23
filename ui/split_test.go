package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/yuyamada/cctail/session"
)

// TestSplitOpenClose verifies that opening a split loads messages into the right
// pane and that closing restores the left pane to full width.
func TestSplitOpenClose(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})

	// Simulate receiving a splitOpenedMsg with an empty session.
	tc := session.ToolCall{
		ID:    "tool1",
		Name:  "Bash",
		Input: []byte(`{"command":"ls"}`),
		Result: &session.ToolResult{
			Content: "file.go",
			IsError: false,
		},
	}
	msg := session.Message{
		UUID:   "m1",
		Role:   session.RoleAssistant,
		Blocks: []session.Block{tc},
	}

	// Create a minimal watcher pointing at a temp file so we can test without
	// a real session path being required at the struct level.
	tmpFile := filepath.Join(t.TempDir(), "test.jsonl")
	if err := os.WriteFile(tmpFile, []byte{}, 0o644); err != nil {
		t.Fatal(err)
	}
	watcher, err := session.NewWatcher(tmpFile)
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()

	info := session.SessionInfo{Path: tmpFile, ShortID: "test"}
	parser := session.NewParser()

	splitModel := NewModel(Config{Width: 39, Height: 24, SessionInfo: info})
	splitModel.AddMessage(msg)

	// Wire up the split manually (simulating what splitOpenedMsg handler does).
	m.splitPane = &splitModel
	m.splitWatcher = watcher
	m.splitParser = parser
	m.width = 40
	m.viewport.Width = 40
	m.toolRenderCache = make(map[string]string)
	m.refreshViewport()

	if m.splitPane == nil {
		t.Fatal("splitPane should be set")
	}
	if m.width != 40 {
		t.Errorf("left pane width should be 40, got %d", m.width)
	}

	// Close split: left pane should restore to cfg.Width.
	m.closeSplit()

	if m.splitPane != nil {
		t.Error("splitPane should be nil after closeSplit")
	}
	if m.splitWatcher != nil {
		t.Error("splitWatcher should be nil after closeSplit")
	}
	if m.width != 80 {
		t.Errorf("width should restore to 80 after closeSplit, got %d", m.width)
	}
	if !m.activePaneLeft {
		t.Error("activePaneLeft should be true after closeSplit")
	}
}

// TestSplitKeyRouting checks that Tab toggles activePaneLeft and that
// S (Shift+S) closes the split.
func TestSplitActivePaneToggle(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	if !m.activePaneLeft {
		t.Error("activePaneLeft should default to true")
	}

	// Without a split pane, Tab should do nothing (no panic).
	newM, _ := m.Update(tabKeyMsg())
	if sm, ok := newM.(Model); ok {
		if !sm.activePaneLeft {
			t.Error("Tab without split pane should not change activePaneLeft")
		}
	}

	// Add a split pane and verify Tab toggles.
	m.splitPane = &Model{}
	newM, _ = m.Update(tabKeyMsg())
	if sm, ok := newM.(Model); ok {
		if sm.activePaneLeft {
			t.Error("Tab with split pane should switch to right pane")
		}
		// Second Tab switches back.
		sm.splitPane = m.splitPane
		newM2, _ := sm.Update(tabKeyMsg())
		if sm2, ok := newM2.(Model); ok {
			if !sm2.activePaneLeft {
				t.Error("second Tab should switch back to left pane")
			}
		}
	}
}

// TestSplitSelectorOpens checks that S key enters selector mode when sessions exist.
func TestSplitSelectorOpens(t *testing.T) {
	m := NewModel(Config{
		Width:  80,
		Height: 24,
		AllSessions: []session.SessionInfo{
			{ShortID: "abc1234", Path: "/tmp/a"},
			{ShortID: "def5678", Path: "/tmp/b"},
		},
	})

	newM, _ := m.Update(shiftSKeyMsg())
	sm, ok := newM.(Model)
	if !ok {
		t.Fatal("Update should return Model")
	}
	if !sm.selectorMode {
		t.Error("S key should enter selectorMode when sessions exist")
	}
	if sm.selectorIdx != 0 {
		t.Errorf("selectorIdx should start at 0, got %d", sm.selectorIdx)
	}

	// Esc should exit selector mode.
	newM2, _ := sm.Update(escKeyMsg())
	if sm2, ok := newM2.(Model); ok {
		if sm2.selectorMode {
			t.Error("Esc should exit selectorMode")
		}
	}
}

// TestSplitSelectorNoSessionsNoOp checks that S key shows status when no sessions available.
func TestSplitSelectorNoSessions(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24}) // no AllSessions

	newM, _ := m.Update(shiftSKeyMsg())
	sm, ok := newM.(Model)
	if !ok {
		t.Fatal("Update should return Model")
	}
	if sm.selectorMode {
		t.Error("S key with no sessions should not enter selectorMode")
	}
	if sm.statusLabel != "no sessions available" {
		t.Errorf("expected 'no sessions available' status, got %q", sm.statusLabel)
	}
}

// TestSplitSelectorNavigation checks j/k navigation in selector mode.
func TestSplitSelectorNavigation(t *testing.T) {
	m := NewModel(Config{
		Width:  80,
		Height: 24,
		AllSessions: []session.SessionInfo{
			{ShortID: "a"},
			{ShortID: "b"},
			{ShortID: "c"},
		},
	})
	m.selectorMode = true
	m.selectorIdx = 0

	// j advances
	newM, _ := m.Update(jKeyMsg())
	if sm, ok := newM.(Model); ok {
		if sm.selectorIdx != 1 {
			t.Errorf("j should advance to 1, got %d", sm.selectorIdx)
		}
		// j again
		sm.selectorMode = true
		newM2, _ := sm.Update(jKeyMsg())
		if sm2, ok := newM2.(Model); ok {
			if sm2.selectorIdx != 2 {
				t.Errorf("j should advance to 2, got %d", sm2.selectorIdx)
			}
			// j wraps
			sm2.selectorMode = true
			newM3, _ := sm2.Update(jKeyMsg())
			if sm3, ok := newM3.(Model); ok {
				if sm3.selectorIdx != 0 {
					t.Errorf("j should wrap to 0, got %d", sm3.selectorIdx)
				}
			}
		}
	}
}

// TestSplitClosedWithS verifies that S closes the split when one is open.
func TestSplitClosedWithS(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "test.jsonl")
	if err := os.WriteFile(tmpFile, []byte{}, 0o644); err != nil {
		t.Fatal(err)
	}
	watcher, err := session.NewWatcher(tmpFile)
	if err != nil {
		t.Fatal(err)
	}

	m := NewModel(Config{Width: 80, Height: 24})
	split := NewModel(Config{Width: 39, Height: 24})
	m.splitPane = &split
	m.splitWatcher = watcher
	m.splitParser = session.NewParser()
	m.width = 40
	m.viewport.Width = 40

	newM, _ := m.Update(shiftSKeyMsg())
	sm, ok := newM.(Model)
	if !ok {
		t.Fatal("Update should return Model")
	}
	if sm.splitPane != nil {
		t.Error("S key with open split should close it")
	}
	if sm.width != 80 {
		t.Errorf("width should restore to 80, got %d", sm.width)
	}
}

// --- key message helpers ---

func tabKeyMsg() tea.KeyMsg     { return tea.KeyMsg{Type: tea.KeyTab} }
func escKeyMsg() tea.KeyMsg     { return tea.KeyMsg{Type: tea.KeyEscape} }
func shiftSKeyMsg() tea.KeyMsg  { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("S")} }
func jKeyMsg() tea.KeyMsg       { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")} }
