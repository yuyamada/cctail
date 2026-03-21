package render

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/yuyamada/cctail/session"
)

// Options controls how a message is rendered.
type Options struct {
	Width         int
	Minimal       bool            // reserved for Task 3
	ExpandedTools map[string]bool // set of tool call IDs that are expanded
}

// UserText renders a user text block with ❯ prefix and gray background.
func UserText(text string, width int) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if i == 0 {
			lines[i] = "❯ " + line
		} else {
			lines[i] = "  " + line
		}
	}
	joined := strings.Join(lines, "\n")
	style := lipgloss.NewStyle().Background(lipgloss.Color("237"))
	if width > 0 {
		style = style.Width(width)
	}
	return style.Render(joined)
}

// Message renders a single Message to a string ready for the viewport.
func Message(msg session.Message, opts Options) string {
	var sb strings.Builder

	for _, block := range msg.Blocks {
		switch b := block.(type) {
		case session.TextBlock:
			if msg.Role == session.RoleUser {
				sb.WriteString(UserText(b.Text, opts.Width))
				sb.WriteString("\n")
			} else {
				sb.WriteString(b.Text)
				sb.WriteString("\n")
			}
		case session.ToolCall:
			if opts.ExpandedTools[b.ID] {
				sb.WriteString(ToolExpanded(b, opts.Width))
			} else {
				sb.WriteString(ToolLine(b, opts.Width))
			}
			sb.WriteString("\n")
		}
	}

	return sb.String()
}
