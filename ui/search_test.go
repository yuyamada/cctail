package ui

import (
	"strings"
	"testing"

	"github.com/yuyamada/cctail/session"
)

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

func TestHighlightSearchInLine(t *testing.T) {
	tests := []struct {
		name       string
		line       string
		query      string
		currentCol int
		wantCode   string
		wantMatch  bool
	}{
		{
			name:       "non-focused match dark gray",
			line:       "hello world",
			query:      "hello",
			currentCol: -1,
			wantCode:   "\x1b[48;5;239m",
			wantMatch:  true,
		},
		{
			name:       "focused match orange",
			line:       "hello world",
			query:      "hello",
			currentCol: 0,
			wantCode:   "\x1b[48;5;214m",
			wantMatch:  true,
		},
		{
			name:       "no match unchanged",
			line:       "hello world",
			query:      "xyz",
			currentCol: -1,
			wantCode:   "\x1b[48;5;239m",
			wantMatch:  false,
		},
		{
			name:       "case insensitive",
			line:       "Hello World",
			query:      "hello",
			currentCol: -1,
			wantCode:   "\x1b[48;5;239m",
			wantMatch:  true,
		},
		{
			name:       "match within ansi",
			line:       "\x1b[32mhello\x1b[0m world",
			query:      "hello",
			currentCol: -1,
			wantCode:   "\x1b[48;5;239m",
			wantMatch:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := highlightSearchInLine(tt.line, tt.query, tt.currentCol)
			has := strings.Contains(got, tt.wantCode)
			if has != tt.wantMatch {
				t.Errorf("highlightSearchInLine(%q, %q, %d): contains %q = %v, want %v\ngot: %q",
					tt.line, tt.query, tt.currentCol, tt.wantCode, has, tt.wantMatch, got)
			}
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
	// No focused match — all 3 should be dark gray.
	got := highlightSearchInLine(line, "foo", -1)
	count := strings.Count(got, "\x1b[48;5;239m")
	if count != 3 {
		t.Errorf("expected 3 dark gray highlights for 3 occurrences of 'foo', got %d\nline: %q", count, got)
	}
	// Focus the second match (col 8) — it should be orange, others dark gray.
	got2 := highlightSearchInLine(line, "foo", 8)
	if strings.Count(got2, "\x1b[48;5;214m") != 1 {
		t.Errorf("expected 1 orange highlight for focused match, got: %q", got2)
	}
	if strings.Count(got2, "\x1b[48;5;239m") != 2 {
		t.Errorf("expected 2 dark gray highlights for non-focused matches, got: %q", got2)
	}
}

func TestHighlightSearchInLineBgRestored(t *testing.T) {
	line := "\x1b[48;5;52mred bg hello world\x1b[49m"
	got := highlightSearchInLine(line, "hello", -1)
	if !strings.Contains(got, "\x1b[48;5;52m") {
		t.Errorf("bg color should be restored after match end\ngot: %q", got)
	}
}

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
	if len(m.searchMatches) != 1 || m.searchMatches[0].line != 0 {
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
	// Descending order: newest (bottom) first.
	wantLines := []int{3, 2, 0}
	if len(m.searchMatches) != len(wantLines) {
		t.Fatalf("expected %d matches, got %d: %v", len(wantLines), len(m.searchMatches), m.searchMatches)
	}
	for i, v := range wantLines {
		if m.searchMatches[i].line != v {
			t.Errorf("match[%d]: want line %d, got %d", i, v, m.searchMatches[i].line)
		}
	}
}

func TestComputeSearchMatches_MultiplePerLine(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.content = "foo foo foo\nbar"
	m.searchQuery = "foo"
	m.computeSearchMatches()
	// 3 occurrences on line 0, descending col order (newest-first sort).
	if len(m.searchMatches) != 3 {
		t.Fatalf("expected 3 per-occurrence matches, got %d: %v", len(m.searchMatches), m.searchMatches)
	}
	wantCols := []int{8, 4, 0}
	for i, wc := range wantCols {
		if m.searchMatches[i].line != 0 {
			t.Errorf("match[%d]: want line 0, got %d", i, m.searchMatches[i].line)
		}
		if m.searchMatches[i].col != wc {
			t.Errorf("match[%d]: want col %d, got %d", i, wc, m.searchMatches[i].col)
		}
	}
}

func TestComputeSearchMatches_AnsiContent(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.content = "\x1b[32mhello\x1b[0m world\nfoo bar"
	m.searchQuery = "hello"
	m.computeSearchMatches()
	if len(m.searchMatches) != 1 || m.searchMatches[0].line != 0 {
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

func testMatches(lines ...int) []searchMatch {
	var ms []searchMatch
	for _, l := range lines {
		ms = append(ms, searchMatch{line: l, col: 0})
	}
	return ms
}

func TestNextMatchWraps(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.searchMatches = testMatches(0, 5, 10)
	m.searchIdx = 2 // at last

	m.nextMatch()
	if m.searchIdx != 0 {
		t.Errorf("nextMatch at last should wrap to 0, got %d", m.searchIdx)
	}
}

func TestPrevMatchWraps(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.searchMatches = testMatches(0, 5, 10)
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
	m.searchMatches = testMatches(0, 5, 10)
	m.searchIdx = 0

	m.nextMatch()
	if m.searchIdx != 1 {
		t.Errorf("nextMatch should advance to 1, got %d", m.searchIdx)
	}
}

func TestPrevMatchDecrements(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	m.searchMatches = testMatches(0, 5, 10)
	m.searchIdx = 2

	m.prevMatch()
	if m.searchIdx != 1 {
		t.Errorf("prevMatch should decrement to 1, got %d", m.searchIdx)
	}
}

func TestComputeSearchMatches_CollapsedToolCall(t *testing.T) {
	// A collapsed ToolCall whose result content contains the query should
	// appear in searchMatches even though it's not in the visible content.
	m := NewModel(Config{Width: 80, Height: 24})
	tc := session.ToolCall{
		ID:    "tool1",
		Name:  "Bash",
		Input: []byte(`{"command":"echo hello"}`),
		Result: &session.ToolResult{
			Content: "hidden result text",
			IsError: false,
		},
	}
	msg := session.Message{
		UUID:   "m1",
		Role:   session.RoleAssistant,
		Blocks: []session.Block{tc},
	}
	m.AddMessage(msg)
	// Block is collapsed by default (not in expandedTools).

	m.searchQuery = "hidden result"
	m.computeSearchMatches()

	if len(m.searchMatches) == 0 {
		t.Fatal("collapsed ToolCall content should be searchable, got no matches")
	}
}

func TestExpandMatchIfCollapsed_AutoExpands(t *testing.T) {
	// expandMatchIfCollapsed should expand a collapsed block when navigated to.
	m := NewModel(Config{Width: 80, Height: 24})
	tc := session.ToolCall{
		ID:    "tool2",
		Name:  "Read",
		Input: []byte(`{"file_path":"secret.go"}`),
		Result: &session.ToolResult{
			Content: "package secret",
			IsError: false,
		},
	}
	msg := session.Message{
		UUID:   "m2",
		Role:   session.RoleAssistant,
		Blocks: []session.Block{tc},
	}
	m.AddMessage(msg)

	m.searchQuery = "package secret"
	m.computeSearchMatches()
	if len(m.searchMatches) == 0 {
		t.Fatal("expected match in collapsed tool call, got none")
	}

	m.expandMatchIfCollapsed()

	if !m.expandedTools["tool2"] {
		t.Error("expandMatchIfCollapsed should have expanded the matched block")
	}
}

func TestSyncFocusToSearchMatch(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	tc := session.ToolCall{
		ID:    "tool-sync",
		Name:  "Bash",
		Input: []byte(`{"command":"echo hello"}`),
		Result: &session.ToolResult{
			Content: "line1\nfind me here\nline3",
			IsError: false,
		},
	}
	msg := session.Message{
		UUID:   "m-sync",
		Role:   session.RoleAssistant,
		Blocks: []session.Block{tc},
	}
	m.AddMessage(msg)
	// Expand the tool so the result lines are visible in content.
	m.expandedTools["tool-sync"] = true
	m.refreshViewport()

	m.searchQuery = "find me"
	m.computeSearchMatches()
	if len(m.searchMatches) == 0 {
		t.Fatal("expected at least one search match")
	}

	// Set focus to something else to simulate pre-search state.
	m.focusedID = ""
	m.cursorLine = 0
	m.cursorCol = 0

	m.syncFocusToSearchMatch()

	if m.focusedID != "tool-sync" {
		t.Errorf("focusedID should be %q, got %q", "tool-sync", m.focusedID)
	}
	matchLine := m.searchMatches[m.searchIdx].line
	if m.cursorLine != matchLine {
		t.Errorf("cursorLine should be %d (match line), got %d", matchLine, m.cursorLine)
	}
	if m.cursorCol != 1 {
		t.Errorf("cursorCol should be 1, got %d", m.cursorCol)
	}
}

func TestParseSearchPrefix(t *testing.T) {
	tests := []struct {
		query     string
		prefix    string
		remainder string
	}{
		{"hello", "", "hello"},
		{"tool:Bash", "tool:", "Bash"},
		{"tool:", "tool:", ""},
		{"Tool:Read", "tool:", "Read"},
		{"error:", "error:", ""},
		{"error:permission", "error:", "permission"},
		{"ERROR:denied", "error:", "denied"},
		{"toolbox", "", "toolbox"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			p, r := parseSearchPrefix(tt.query)
			if p != tt.prefix || r != tt.remainder {
				t.Errorf("parseSearchPrefix(%q) = (%q, %q), want (%q, %q)",
					tt.query, p, r, tt.prefix, tt.remainder)
			}
		})
	}
}
