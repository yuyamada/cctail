# Session List Color Unification Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Unify the session list picker's color scheme with the main log view's palette.

**Architecture:** Customize the Bubble Tea `list.DefaultDelegate` styles and `list.Styles` in `NewPickerModel` using the same ANSI 256-color codes already used in `ui/model.go` and `render/`. Single-file change.

**Tech Stack:** Go, Bubble Tea (bubbles/list), lipgloss

---

### Task 1: Add picker style test

**Files:**
- Create: `ui/picker_test.go`

- [ ] **Step 1: Write the failing test**

```go
package ui_test

import (
	"testing"

	"github.com/charmbracelet/bubbles/list"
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

	// Verify delegate styles use our palette colors.
	d, ok := m.List().ItemDelegate().(list.DefaultDelegate)
	if !ok {
		t.Fatal("expected DefaultDelegate")
	}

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
```

- [ ] **Step 2: Expose List() accessor on PickerModel**

We need `PickerModel.List()` to be accessible from tests. Add to `ui/picker.go`:

```go
// List returns the underlying list model for inspection (e.g. in tests).
func (m PickerModel) List() list.Model { return m.list }
```

- [ ] **Step 3: Run test to verify it fails**

Run: `cd .worktrees/session-list-colors && go test ./ui/ -run TestPickerModelStyles -v`
Expected: FAIL — styles don't match our palette yet.

- [ ] **Step 4: Commit test**

```bash
git add ui/picker_test.go ui/picker.go
git commit -m "test(ui): add picker style assertions for color unification"
```

---

### Task 2: Customize picker styles

**Files:**
- Modify: `ui/picker.go` — `NewPickerModel` function (line 33-42)

- [ ] **Step 1: Add lipgloss import and style customization**

Replace the `NewPickerModel` function body in `ui/picker.go`:

```go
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

	// Override list chrome styles to match main view palette.
	ls := l.Styles
	ls.Title = lipgloss.NewStyle().
		Foreground(lipgloss.Color("12")).
		Bold(true).
		Padding(0, 1)
	ls.TitleBar = lipgloss.NewStyle().Padding(0, 0, 1, 2)
	l.Styles = ls

	return PickerModel{list: l}
}
```

- [ ] **Step 2: Style the footer text**

Update `View()` in `ui/picker.go`:

```go
var stylePickerFooter = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

func (m PickerModel) View() string {
	footer := stylePickerFooter.Render("\n  j/k:navigate  Enter:select  q:quit")
	return m.list.View() + footer
}
```

- [ ] **Step 3: Run tests to verify they pass**

Run: `cd .worktrees/session-list-colors && go test ./ui/ -run TestPickerModelStyles -v`
Expected: PASS

- [ ] **Step 4: Run full test suite**

Run: `cd .worktrees/session-list-colors && go test ./...`
Expected: All tests pass.

- [ ] **Step 5: Build and verify compilation**

Run: `cd .worktrees/session-list-colors && go build ./...`
Expected: Clean build, no errors.

- [ ] **Step 6: Commit**

```bash
git add ui/picker.go
git commit -m "feat(ui): unify session list colors with main view palette

Closes #116"
```
