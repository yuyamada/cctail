package render

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/yuyamada/cctail/session"
)

// Options controls how a message is rendered.
type Options struct {
	Width         int
	Minimal       bool            // true when terminal width < 40
	FocusedTool   string          // tool call ID that is currently focused
	ExpandedTools map[string]bool // set of tool call IDs that are expanded
}

var (
	styleUserHeader      = lipgloss.NewStyle().Foreground(lipgloss.Color("4")).Bold(true)
	styleAssistantHeader = lipgloss.NewStyle().Foreground(lipgloss.Color("5")).Bold(true)
	styleBullet          = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

// Message renders a single Message to a string ready for the viewport.
func Message(msg session.Message, opts Options) string {
	var sb strings.Builder

	// Header line
	timeStr := msg.Timestamp.Format("15:04:05")
	headerStyle := styleAssistantHeader
	if msg.Role == session.RoleUser {
		headerStyle = styleUserHeader
	}
	if opts.Minimal {
		timeStr = msg.Timestamp.Format("15:04")
		sb.WriteString(headerStyle.Render(fmt.Sprintf("● %s %s", msg.Role, timeStr)))
		sb.WriteString("\n")
		for _, block := range msg.Blocks {
			switch b := block.(type) {
			case session.TextBlock:
				firstLine := strings.SplitN(b.Text, "\n", 2)[0]
				sb.WriteString(firstLine + "\n")
			case session.ToolCall:
				sb.WriteString(styleBullet.Render(fmt.Sprintf("• %s", b.Name)) + "\n")
			}
		}
		return sb.String()
	}

	sb.WriteString(headerStyle.Render(fmt.Sprintf("● %s  %s", msg.Role, timeStr)))
	sb.WriteString("\n")

	for _, block := range msg.Blocks {
		switch b := block.(type) {
		case session.TextBlock:
			sb.WriteString(b.Text)
			sb.WriteString("\n")
		case session.ToolCall:
			focused := b.ID == opts.FocusedTool
			expanded := opts.ExpandedTools[b.ID]
			if expanded {
				sb.WriteString(ToolExpanded(b, opts.Width))
			} else {
				sb.WriteString(ToolLine(b, focused, opts.Width))
			}
			sb.WriteString("\n")
		}
	}

	return sb.String()
}
