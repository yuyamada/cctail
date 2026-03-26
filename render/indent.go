package render

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// IndentWidth is the visual width of one nesting level ("▌" = 1 char).
const IndentWidth = 1

// IndentBlock prefixes each non-empty line with a dim "▌" nesting marker
// in the given color. Returns the input unchanged when depth is 0.
func IndentBlock(s string, depth int, color lipgloss.Color) string {
	if depth <= 0 {
		return s
	}
	marker := lipgloss.NewStyle().Foreground(color).Render("▌")
	prefix := strings.Repeat(marker, depth)
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}
