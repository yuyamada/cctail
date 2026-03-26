package render

import (
	"strings"
	"testing"
)

func TestIndentBlock(t *testing.T) {
	input := "line1\nline2\nline3\n"
	got := IndentBlock(input, 1)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	for i, line := range lines {
		if !strings.Contains(line, "│") {
			t.Errorf("line %d: want '│' border, got %q", i, line)
		}
	}
}

func TestIndentBlockDepth2(t *testing.T) {
	input := "line1\nline2\n"
	got := IndentBlock(input, 2)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	for i, line := range lines {
		// Should contain two │ characters for depth 2
		count := strings.Count(line, "│")
		if count < 2 {
			t.Errorf("line %d: want 2 '│' borders at depth 2, got %d in %q", i, count, line)
		}
	}
}

func TestIndentBlockZeroDepth(t *testing.T) {
	input := "line1\nline2\n"
	got := IndentBlock(input, 0)
	if got != input {
		t.Errorf("depth 0 should return input unchanged, got %q", got)
	}
}
