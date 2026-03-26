package render

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const indentWidth = 2 // "│ " = 2 visual chars per depth level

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
