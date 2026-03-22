# Search with Highlight and n/N Navigation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add `less`-style incremental search to cctail's TUI — press `/` to search, all matches highlighted inline, `n`/`N` navigate between them.

**Architecture:** Add search state fields to `ui.Model`. A new `ui/search.go` file handles ANSI-aware text search and highlight injection. `setViewportContent()` applies search highlights before the existing cursor highlight in the rendering pipeline.

**Tech Stack:** Go, Bubble Tea (`github.com/charmbracelet/bubbletea`), lipgloss, same ANSI-walking pattern as the existing `insertCursorAt` function.

**Spec:** `docs/superpowers/specs/2026-03-22-search-highlight-design.md`

---

## File Map

| File | Action | Responsibility |
|---|---|---|
| `ui/search.go` | Create | `ansiStrip`, `highlightSearchInLine`, `computeSearchMatches`, `scrollToCurrentMatch`, `nextMatch`, `prevMatch` |
| `ui/search_test.go` | Create | White-box unit tests for all functions in `search.go` (`package ui`) |
| `ui/model.go` | Modify | Add search fields to `Model`, init `searchIdx=-1` in `NewModel`, wire `Update()`, update `setViewportContent()`, update `renderFooter()` |
| `ui/keymap.go` | Modify | Add `SearchNext`/`SearchPrev` bindings (documentation only) |
| `ui/model_test.go` | Modify | Integration tests for search key flows and footer states |

---

## Task 1: `ansiStrip` utility

**Files:**
- Create: `ui/search.go`
- Create: `ui/search_test.go`

- [ ] **Step 1: Write the failing test**

Create `ui/search_test.go`:

```go
package ui

import "testing"

func TestAnsiStrip(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"plain", "hello world", "hello world"},
		{"color code", "\x1b[32mhello\x1b[0m", "hello"},
		{"256 color bg", "\x1b[48;5;214mfoo\x1b[49m", "foo"},
		{"nested sequences", "\x1b[1m\x1b[32mbold green\x1b[0m", "bold green"},
		{"empty", "", ""},
		{"only escape", "\x1b[0m", ""},
		{"multibyte rune", "\x1b[32m日本語\x1b[0m", "日本語"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ansiStrip(tt.input)
			if got != tt.want {
				t.Errorf("ansiStrip(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run to verify it fails**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./ui/ -run TestAnsiStrip -v
```

Expected: `undefined: ansiStrip`

- [ ] **Step 3: Implement `ansiStrip`**

Create `ui/search.go`:

```go
package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// ansiStrip removes all CSI escape sequences from s, returning only visible text.
func ansiStrip(s string) string {
	var out strings.Builder
	i := 0
	for i < len(s) {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) {
				j++
			}
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		out.WriteRune(r)
		i += size
	}
	return out.String()
}
```

- [ ] **Step 4: Run to verify it passes**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./ui/ -run TestAnsiStrip -v
```

Expected: `PASS`

- [ ] **Step 5: Commit**

```bash
cd /Users/yuyamada/workspace/cctail && git add ui/search.go ui/search_test.go && git commit -m "feat(ui/search): add ansiStrip utility"
```

---

## Task 2: `highlightSearchInLine`

**Files:**
- Modify: `ui/search.go`
- Modify: `ui/search_test.go`

- [ ] **Step 1: Write the failing tests**

Append to `ui/search_test.go`:

```go
func TestHighlightSearchInLine(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		query     string
		isCurrent bool
		// We test that the stripped output of the highlighted line
		// still contains the query text, and that highlight codes are present.
		wantCode  string // expected ANSI code injected
		wantMatch bool   // true: should contain wantCode; false: should NOT
	}{
		{
			name:      "plain match yellow",
			line:      "hello world",
			query:     "hello",
			isCurrent: false,
			wantCode:  "\x1b[43m",
			wantMatch: true,
		},
		{
			name:      "current match orange",
			line:      "hello world",
			query:     "hello",
			isCurrent: true,
			wantCode:  "\x1b[48;5;214m",
			wantMatch: true,
		},
		{
			name:      "no match unchanged",
			line:      "hello world",
			query:     "xyz",
			isCurrent: false,
			wantCode:  "\x1b[43m",
			wantMatch: false,
		},
		{
			name:      "case insensitive",
			line:      "Hello World",
			query:     "hello",
			isCurrent: false,
			wantCode:  "\x1b[43m",
			wantMatch: true,
		},
		{
			name:      "match within ansi",
			line:      "\x1b[32mhello\x1b[0m world",
			query:     "hello",
			isCurrent: false,
			wantCode:  "\x1b[43m",
			wantMatch: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := highlightSearchInLine(tt.line, tt.query, tt.isCurrent)
			has := strings.Contains(got, tt.wantCode)
			if has != tt.wantMatch {
				t.Errorf("highlightSearchInLine(%q, %q, %v): contains %q = %v, want %v\ngot: %q",
					tt.line, tt.query, tt.isCurrent, tt.wantCode, has, tt.wantMatch, got)
			}
			// Visible text must still contain the query text (case-insensitive)
			if tt.wantMatch {
				if !strings.Contains(strings.ToLower(ansiStrip(got)), strings.ToLower(tt.query)) {
					t.Errorf("stripped output should still contain query %q, got stripped: %q", tt.query, ansiStrip(got))
				}
			}
		})
	}
}

func TestHighlightSearchInLineMultipleMatches(t *testing.T) {
	line := "foo bar foo baz foo"
	got := highlightSearchInLine(line, "foo", false)
	count := strings.Count(got, "\x1b[43m")
	if count != 3 {
		t.Errorf("expected 3 highlight starts for 3 occurrences of 'foo', got %d\nline: %q", count, got)
	}
}

func TestHighlightSearchInLineBgRestored(t *testing.T) {
	// Line with a bg color wrapping text; match is in the middle.
	// After the match highlight closes, the pre-existing bg should be restored.
	line := "\x1b[48;5;52mred bg hello world\x1b[49m"
	got := highlightSearchInLine(line, "hello", false)
	// After \x1b[49m closes the yellow, the red bg \x1b[48;5;52m should reappear.
	if !strings.Contains(got, "\x1b[48;5;52m") {
		t.Errorf("bg color should be restored after match end\ngot: %q", got)
	}
}
```

- [ ] **Step 2: Run to verify tests fail**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./ui/ -run TestHighlight -v
```

Expected: `undefined: highlightSearchInLine`

- [ ] **Step 3: Implement `highlightSearchInLine`**

Append to `ui/search.go` (after `ansiStrip`). **Ensure `unicode` is present in the import block** — `ansiStrip` only uses `utf8` and `strings`, so add `"unicode"` to the imports if it isn't there yet:

```go
// highlightSearchInLine injects ANSI highlight codes around all case-insensitive
// occurrences of query in line, which may contain ANSI escape sequences.
// isCurrent selects orange (current match) vs yellow (all other matches).
// Uses the same trackBg mechanism as insertCursorAt to restore pre-existing
// background colors after each match span ends.
func highlightSearchInLine(line, query string, isCurrent bool) string {
	if query == "" {
		return line
	}

	// Collect visible runes and their byte offsets in the original string.
	type visChar struct {
		r      rune
		offset int
	}
	var vis []visChar
	i := 0
	for i < len(line) {
		if line[i] == '\x1b' && i+1 < len(line) && line[i+1] == '[' {
			j := i + 2
			for j < len(line) && (line[j] < 0x40 || line[j] > 0x7e) {
				j++
			}
			if j < len(line) {
				j++
			}
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(line[i:])
		vis = append(vis, visChar{r: r, offset: i})
		i += size
	}
	if len(vis) == 0 {
		return line
	}

	// Build lowercase rune slice for matching.
	qRunes := []rune(strings.ToLower(query))
	visLower := make([]rune, len(vis))
	for idx, vc := range vis {
		visLower[idx] = unicode.ToLower(vc.r)
	}

	// Find all match spans (rune indices into vis).
	type span struct{ start, end int }
	var spans []span
	for idx := 0; idx <= len(vis)-len(qRunes); {
		match := true
		for j := 0; j < len(qRunes); j++ {
			if visLower[idx+j] != qRunes[j] {
				match = false
				break
			}
		}
		if match {
			spans = append(spans, span{idx, idx + len(qRunes)})
			idx += len(qRunes)
		} else {
			idx++
		}
	}
	if len(spans) == 0 {
		return line
	}

	hlColor := "\x1b[43m" // yellow
	if isCurrent {
		hlColor = "\x1b[48;5;214m" // orange
	}

	// Replay original string, injecting highlight codes at match boundaries.
	// activeBg tracks the current background color as seen by the replayer.
	// bgAtMatchStart captures the bg value at the moment a span opens, so that
	// after the span closes we restore the background that was active *before*
	// the match started — not whatever activeBg has become due to CSI sequences
	// embedded inside the match span.
	var out strings.Builder
	activeBg := "\x1b[49m"
	bgAtMatchStart := "\x1b[49m"
	i = 0
	visIdx := 0
	spanIdx := 0

	for i < len(line) {
		if line[i] == '\x1b' && i+1 < len(line) && line[i+1] == '[' {
			j := i + 2
			for j < len(line) && (line[j] < 0x40 || line[j] > 0x7e) {
				j++
			}
			if j < len(line) {
				j++
			}
			seq := line[i:j]
			if len(seq) > 0 && seq[len(seq)-1] == 'm' {
				activeBg = trackBg(activeBg, seq, line[i+2:j-1])
			}
			out.WriteString(seq)
			i = j
			continue
		}

		r, size := utf8.DecodeRuneInString(line[i:])

		// Inject start-of-highlight before this rune; snapshot bg at entry.
		if spanIdx < len(spans) && visIdx == spans[spanIdx].start {
			bgAtMatchStart = activeBg // save bg from before the match
			out.WriteString(hlColor)
		}

		out.WriteRune(r)
		visIdx++
		i += size

		// Inject end-of-highlight after this rune; restore pre-match bg.
		if spanIdx < len(spans) && visIdx == spans[spanIdx].end {
			out.WriteString("\x1b[49m")
			out.WriteString(bgAtMatchStart) // restore bg from before match, not current
			spanIdx++
		}
	}

	return out.String()
}
```

- [ ] **Step 4: Run to verify tests pass**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./ui/ -run TestHighlight -v
```

Expected: all tests `PASS`

- [ ] **Step 5: Commit**

```bash
cd /Users/yuyamada/workspace/cctail && git add ui/search.go ui/search_test.go && git commit -m "feat(ui/search): add highlightSearchInLine"
```

---

## Task 3: Model search state + `computeSearchMatches`

**Files:**
- Modify: `ui/model.go` (add fields + initialize in `NewModel`)
- Modify: `ui/search.go` (add `computeSearchMatches`)
- Modify: `ui/search_test.go` (add tests)

- [ ] **Step 1: Write the failing tests**

Append to `ui/search_test.go`:

```go
func TestComputeSearchMatches_EmptyQuery(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.content = "hello world\nfoo bar\nbaz"
	m.computeSearchMatches()
	if len(m.searchMatches) != 0 {
		t.Errorf("empty query should produce no matches, got %v", m.searchMatches)
	}
	if m.searchIdx != -1 {
		t.Errorf("searchIdx should be -1 for empty query, got %d", m.searchIdx)
	}
}

func TestComputeSearchMatches_CaseInsensitive(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.content = "Hello World\nfoo BAR\nbaz"
	m.searchQuery = "hello"
	m.computeSearchMatches()
	if len(m.searchMatches) != 1 || m.searchMatches[0] != 0 {
		t.Errorf("expected match on line 0, got %v", m.searchMatches)
	}
	if m.searchIdx != 0 {
		t.Errorf("searchIdx should be 0 when matches exist, got %d", m.searchIdx)
	}
}

func TestComputeSearchMatches_MultiLine(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.content = "foo bar\nhello\nfoo baz\nfoo"
	m.searchQuery = "foo"
	m.computeSearchMatches()
	want := []int{0, 2, 3}
	if len(m.searchMatches) != len(want) {
		t.Fatalf("expected matches %v, got %v", want, m.searchMatches)
	}
	for i, v := range want {
		if m.searchMatches[i] != v {
			t.Errorf("match[%d]: want %d, got %d", i, v, m.searchMatches[i])
		}
	}
}

func TestComputeSearchMatches_DeduplicatesPerLine(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.content = "foo foo foo\nbar"
	m.searchQuery = "foo"
	m.computeSearchMatches()
	// Line 0 has 3 occurrences but should produce only 1 entry in searchMatches.
	if len(m.searchMatches) != 1 || m.searchMatches[0] != 0 {
		t.Errorf("each matching line should appear once, got %v", m.searchMatches)
	}
}

func TestComputeSearchMatches_AnsiContent(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.content = "\x1b[32mhello\x1b[0m world\nfoo bar"
	m.searchQuery = "hello"
	m.computeSearchMatches()
	if len(m.searchMatches) != 1 || m.searchMatches[0] != 0 {
		t.Errorf("should match on visible text ignoring ANSI, got %v", m.searchMatches)
	}
}

func TestComputeSearchMatches_NoMatches(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.content = "hello world"
	m.searchQuery = "xyz"
	m.computeSearchMatches()
	if len(m.searchMatches) != 0 {
		t.Errorf("no-match query should produce empty slice, got %v", m.searchMatches)
	}
	if m.searchIdx != -1 {
		t.Errorf("searchIdx should be -1 when no matches, got %d", m.searchIdx)
	}
}
```

- [ ] **Step 2: Run to verify tests fail**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./ui/ -run TestComputeSearch -v
```

Expected: compile error — `searchMatches`, `searchQuery`, `searchIdx` fields not defined on `Model`

- [ ] **Step 3: Add search fields to `Model` and initialize in `NewModel`**

In `ui/model.go`, add four fields to the `Model` struct (after `cursorCol int`):

```go
// Search state
searchMode    bool   // true while user is typing the / query
searchQuery   string // active search string (empty = no search)
searchMatches []int  // line indices (one per line) with at least one match
searchIdx     int    // current match index (-1 = none)
```

In `NewModel`, add **only** `searchIdx: -1,` to the existing return literal (do not replace the whole literal — it has more fields than shown here):

```go
// Add this single line to the existing return Model{...} literal:
searchIdx: -1,
```

- [ ] **Step 4: Implement `computeSearchMatches`**

Append to `ui/search.go`:

```go
// computeSearchMatches rebuilds searchMatches from m.content using m.searchQuery
// (case-insensitive, one entry per matching line). Sets searchIdx to 0 if matches
// exist, -1 otherwise.
func (m *Model) computeSearchMatches() {
	m.searchMatches = nil
	m.searchIdx = -1
	if m.searchQuery == "" {
		return
	}
	q := strings.ToLower(m.searchQuery)
	for i, line := range strings.Split(m.content, "\n") {
		if strings.Contains(strings.ToLower(ansiStrip(line)), q) {
			m.searchMatches = append(m.searchMatches, i)
		}
	}
	if len(m.searchMatches) > 0 {
		m.searchIdx = 0
	}
}
```

- [ ] **Step 5: Run to verify tests pass**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./ui/ -run TestComputeSearch -v
```

Expected: all `PASS`

- [ ] **Step 6: Run full test suite**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./...
```

Expected: all tests pass

- [ ] **Step 7: Commit**

```bash
cd /Users/yuyamada/workspace/cctail && git add ui/model.go ui/search.go ui/search_test.go && git commit -m "feat(ui/search): add search state fields and computeSearchMatches"
```

---

## Task 4: `nextMatch`, `prevMatch`, `scrollToCurrentMatch`

**Files:**
- Modify: `ui/search.go` (add three functions)
- Modify: `ui/search_test.go` (add tests)

- [ ] **Step 1: Write the failing tests**

Append to `ui/search_test.go`:

```go
func TestNextMatchWraps(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.searchMatches = []int{0, 5, 10}
	m.searchIdx = 2 // at last

	m.nextMatch()
	if m.searchIdx != 0 {
		t.Errorf("nextMatch at last should wrap to 0, got %d", m.searchIdx)
	}
}

func TestPrevMatchWraps(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.searchMatches = []int{0, 5, 10}
	m.searchIdx = 0 // at first

	m.prevMatch()
	if m.searchIdx != 2 {
		t.Errorf("prevMatch at first should wrap to last (2), got %d", m.searchIdx)
	}
}

func TestNextMatchNoOp(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.searchMatches = nil
	m.searchIdx = -1

	m.nextMatch() // should not panic
	if m.searchIdx != -1 {
		t.Errorf("nextMatch with no matches should be no-op, got %d", m.searchIdx)
	}
}

func TestPrevMatchNoOp(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.searchMatches = nil
	m.searchIdx = -1

	m.prevMatch() // should not panic
	if m.searchIdx != -1 {
		t.Errorf("prevMatch with no matches should be no-op, got %d", m.searchIdx)
	}
}

func TestNextMatchAdvances(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.searchMatches = []int{0, 5, 10}
	m.searchIdx = 0

	m.nextMatch()
	if m.searchIdx != 1 {
		t.Errorf("nextMatch should advance to 1, got %d", m.searchIdx)
	}
}

func TestPrevMatchDecrements(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.searchMatches = []int{0, 5, 10}
	m.searchIdx = 2

	m.prevMatch()
	if m.searchIdx != 1 {
		t.Errorf("prevMatch should decrement to 1, got %d", m.searchIdx)
	}
}
```

- [ ] **Step 2: Run to verify tests fail**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./ui/ -run "TestNextMatch|TestPrevMatch" -v
```

Expected: `undefined: nextMatch / prevMatch`

- [ ] **Step 3: Implement the three functions**

Append to `ui/search.go`:

```go
// scrollToCurrentMatch scrolls the viewport to bring the current match line into
// view using minimum scroll: if already visible, nothing changes; otherwise snaps
// to top of viewport.
func (m *Model) scrollToCurrentMatch() {
	if m.searchIdx < 0 || m.searchIdx >= len(m.searchMatches) {
		return
	}
	line := m.searchMatches[m.searchIdx]
	if line < m.viewport.YOffset || line >= m.viewport.YOffset+m.viewport.Height {
		m.viewport.SetYOffset(line)
	}
}

// nextMatch advances to the next search match (wrapping), scrolls, and refreshes.
func (m *Model) nextMatch() {
	if len(m.searchMatches) == 0 {
		return
	}
	m.searchIdx = (m.searchIdx + 1) % len(m.searchMatches)
	m.scrollToCurrentMatch()
	m.setViewportContent()
}

// prevMatch moves to the previous search match (wrapping), scrolls, and refreshes.
func (m *Model) prevMatch() {
	if len(m.searchMatches) == 0 {
		return
	}
	m.searchIdx = (m.searchIdx - 1 + len(m.searchMatches)) % len(m.searchMatches)
	m.scrollToCurrentMatch()
	m.setViewportContent()
}
```

- [ ] **Step 4: Run to verify tests pass**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./ui/ -run "TestNextMatch|TestPrevMatch" -v
```

Expected: all `PASS`

- [ ] **Step 5: Run full test suite**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./...
```

Expected: all tests pass

- [ ] **Step 6: Commit**

```bash
cd /Users/yuyamada/workspace/cctail && git add ui/search.go ui/search_test.go && git commit -m "feat(ui/search): add nextMatch, prevMatch, scrollToCurrentMatch"
```

---

## Task 5: Search highlights in `setViewportContent` + footer

**Files:**
- Modify: `ui/model.go` (`setViewportContent`, `renderFooter`)
- Modify: `ui/model_test.go` (integration tests)

- [ ] **Step 1: Write the failing integration tests**

Append to `ui/model_test.go`:

```go
func TestSearchModeFooter(t *testing.T) {
	m := ui.NewModel(ui.Config{Width: 80, Height: 24})
	m.AddMessage(makeMsg(session.RoleAssistant, "hello world"))

	// Press /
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

	// Enter search mode and type "hello"
	m = sendKey(m, "/")
	for _, ch := range "hello" {
		m = sendRune(m, ch)
	}
	// Press Enter to confirm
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
	// Normal footer should contain session info
	if !strings.Contains(view, "L:") {
		t.Errorf("normal footer should contain cursor position L:, got:\n%s", view)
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
```

- [ ] **Step 2: Run to verify tests fail**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./ui/ -run "TestSearch" -v
```

Expected: tests fail (search mode not yet wired in Update)

- [ ] **Step 3: Update `setViewportContent` to apply search highlights**

In `ui/model.go`, replace the `setViewportContent` method:

```go
func (m *Model) setViewportContent() {
	lines := strings.Split(m.content, "\n")
	// Apply search highlights before cursor highlight.
	if m.searchQuery != "" {
		for i, line := range lines {
			isCurrent := m.searchIdx >= 0 &&
				m.searchIdx < len(m.searchMatches) &&
				m.searchMatches[m.searchIdx] == i
			lines[i] = highlightSearchInLine(line, m.searchQuery, isCurrent)
		}
	}
	if m.cursorLine >= 0 && m.cursorLine < len(lines) {
		lines[m.cursorLine] = insertCursorAt(lines[m.cursorLine], m.cursorCol)
	}
	m.viewport.SetContent(strings.Join(lines, "\n"))
}
```

- [ ] **Step 4: Update `renderFooter` to show three states**

In `ui/model.go`, replace `renderFooter`:

```go
func (m Model) renderFooter() string {
	style := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	if m.searchMode {
		return style.Render(fmt.Sprintf("  /%s  Enter:search  Esc:clear", m.searchQuery))
	}
	if m.searchQuery != "" {
		var matchInfo string
		if len(m.searchMatches) > 0 {
			matchInfo = fmt.Sprintf("  [%d/%d]", m.searchIdx+1, len(m.searchMatches))
		} else {
			matchInfo = "  [no match]"
		}
		return style.Render(fmt.Sprintf("  /%s%s  n:next  N:prev  Esc:clear", m.searchQuery, matchInfo))
	}
	sid := m.cfg.SessionInfo.ShortID
	parts := fmt.Sprintf("  [%s]  [L:%d C:%d]", sid, m.cursorLine, m.cursorCol)
	if m.followMode {
		parts += "  [FOLLOW]"
	}
	if m.statusLabel != "" {
		parts += "  [" + m.statusLabel + "]"
	}
	return style.Render(parts)
}
```

- [ ] **Step 5: Run to verify tests still fail (key handler not wired yet)**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./ui/ -run "TestSearch" -v
```

Expected: compile OK, tests fail because `/` key not yet handled in `Update()`. **Do not commit yet** — the tests will pass after Task 6.

---

## Task 6: Key handling + keymap bindings

**Files:**
- Modify: `ui/model.go` (`Update`)
- Modify: `ui/keymap.go`

- [ ] **Step 1: Add `SearchNext`/`SearchPrev` to `KeyMap`**

In `ui/keymap.go`, add two fields and default bindings:

```go
type KeyMap struct {
	ScrollDown  key.Binding
	ScrollUp    key.Binding
	Top         key.Binding
	Bottom      key.Binding
	FocusNext   key.Binding
	FocusPrev   key.Binding
	Expand      key.Binding
	CollapseAll key.Binding
	Follow      key.Binding
	Session     key.Binding
	Quit        key.Binding
	SearchNext  key.Binding // n — documentation only; dispatched via msg.String()
	SearchPrev  key.Binding // N — documentation only; dispatched via msg.String()
}
```

In `DefaultKeyMap()`:

```go
SearchNext: key.NewBinding(key.WithKeys("n")),
SearchPrev: key.NewBinding(key.WithKeys("N")),
```

- [ ] **Step 2: Wire search key handling in `Update()`**

In `ui/model.go`, in the `case tea.KeyMsg:` branch, add search mode handling at the very top, before the existing `switch`:

```go
case tea.KeyMsg:
	// Search mode intercepts all keys first.
	if m.searchMode {
		switch {
		case msg.Type == tea.KeyEscape:
			m.searchMode = false
			m.searchQuery = ""
			m.searchMatches = nil
			m.searchIdx = -1
			m.setViewportContent()
		case msg.Type == tea.KeyEnter:
			m.searchMode = false
			m.scrollToCurrentMatch()
			m.setViewportContent()
		case msg.Type == tea.KeyBackspace:
			if len(m.searchQuery) > 0 {
				runes := []rune(m.searchQuery)
				m.searchQuery = string(runes[:len(runes)-1])
				m.computeSearchMatches()
				m.setViewportContent()
			}
		default:
			if msg.Type == tea.KeyRunes {
				m.searchQuery += msg.String()
				m.computeSearchMatches()
				m.setViewportContent()
			}
		}
		return m, nil
	}
	switch {
	case msg.String() == "/":
		m.searchMode = true
		m.searchQuery = ""
		m.searchMatches = nil
		m.searchIdx = -1
		m.followMode = false
		m.setViewportContent()
		return m, nil
	case msg.String() == "n":
		m.nextMatch() // no-op when searchMatches is empty
		return m, nil
	case msg.String() == "N":
		m.prevMatch() // no-op when searchMatches is empty
		return m, nil
	case msg.String() == "j" || msg.Type == tea.KeyDown:
		// ... existing code unchanged
```

- [ ] **Step 3: Run the search integration tests**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./ui/ -run "TestSearch" -v
```

Expected: all `PASS`

- [ ] **Step 4: Run full test suite**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./...
```

Expected: all tests pass

- [ ] **Step 5: Build to verify no compile errors**

```bash
cd /Users/yuyamada/workspace/cctail && go build ./...
```

Expected: clean build

- [ ] **Step 6: Commit**

```bash
cd /Users/yuyamada/workspace/cctail && git add ui/model.go ui/keymap.go && git commit -m "feat(ui): wire search key handling and n/N navigation"
```

---

## Final Verification

- [ ] **Run full test suite one last time**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./... -v 2>&1 | tail -20
```

Expected: all packages pass, no failures.

- [ ] **Manual smoke test**

Build and run cctail against a real session. Verify:
1. Press `/` → footer changes to `  /  Enter:search  Esc:clear`
2. Type `read` → footer shows `  /read  [1/N]  n:next  N:prev  Esc:clear` and yellow highlights appear
3. Press `n` → scrolls to next match, orange highlight moves
4. Press `N` → scrolls to previous match
5. Press `Escape` → highlights clear, footer returns to normal
6. Press `/` while in follow mode → follow mode disables
