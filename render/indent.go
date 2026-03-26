package render

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// IndentWidth is the visual width of one depth level of "│ " border.
const IndentWidth = 2

var styleIndentBorder = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

// IndentBlock prefixes each non-empty line with depth levels of "│ " border.
// Returns the input unchanged when depth is 0.
func IndentBlock(s string, depth int) string {
	if depth <= 0 {
		return s
	}
	prefix := strings.Repeat(styleIndentBorder.Render("│")+" ", depth)
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}
