package render

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/yuyamada/cctail/session"
)

var (
	styleFocused = lipgloss.NewStyle().Background(lipgloss.Color("237"))
	styleOk      = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleErr     = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	styleSpinner = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleBox     = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
)

// truncateName truncates s to at most n visible characters, appending "…" if cut.
func truncateName(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

// ToolLine renders a single collapsed (or in-flight) tool call line.
// focused applies a background highlight when true.
func ToolLine(tc session.ToolCall, focused bool, width int) string {
	var icon, badge string

	if tc.Result == nil {
		icon = styleSpinner.Render("⟳")
		badge = ""
	} else if tc.Result.IsError {
		icon = "▶"
		badge = styleErr.Render("[err]")
	} else {
		icon = "▶"
		badge = styleOk.Render("[ok]")
	}

	line := fmt.Sprintf("  %s %-12s %s", icon, truncateName(tc.Name, 12), badge)
	if focused {
		line = styleFocused.Width(width).Render(line)
	}
	return line
}

// ToolExpanded renders the full tool call header + output box.
func ToolExpanded(tc session.ToolCall, width int) string {
	var badge string
	if tc.Result != nil {
		if tc.Result.IsError {
			badge = styleErr.Render("[err]")
		} else {
			badge = styleOk.Render("[ok]")
		}
	}

	header := fmt.Sprintf("  ▼ %-12s %s", truncateName(tc.Name, 12), badge)
	if tc.Result == nil {
		return header
	}
	if width < 20 {
		return header
	}

	content := strings.TrimRight(tc.Result.Content, "\n")
	boxWidth := width - 6
	if boxWidth < 10 {
		boxWidth = 10
	}
	box := styleBox.Width(boxWidth).Render(content)
	return header + "\n" + indentBlock(box, "  ")
}

func indentBlock(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = prefix + l
	}
	return strings.Join(lines, "\n")
}
