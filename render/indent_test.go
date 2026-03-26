package render

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestIndentBlock(t *testing.T) {
	input := "line1\nline2\nline3\n"
	got := IndentBlock(input, 1, lipgloss.Color("114"))
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	for i, line := range lines {
		if !strings.Contains(line, "▌") {
			t.Errorf("line %d: want '▌' nesting marker, got %q", i, line)
		}
	}
}

func TestIndentBlockDepth2(t *testing.T) {
	input := "line1\nline2\n"
	got := IndentBlock(input, 2, lipgloss.Color("114"))
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	for i, line := range lines {
		count := strings.Count(line, "▌")
		if count < 2 {
			t.Errorf("line %d: want 2 '▌' markers at depth 2, got %d in %q", i, count, line)
		}
	}
}

func TestIndentBlockZeroDepth(t *testing.T) {
	input := "line1\nline2\n"
	got := IndentBlock(input, 0, lipgloss.Color("114"))
	if got != input {
		t.Errorf("depth 0 should return input unchanged, got %q", got)
	}
}
