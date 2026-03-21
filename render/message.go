package render

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/reflow/wrap"
	"github.com/yuyamada/cctail/session"
)

var (
	styleCodeBlock    = lipgloss.NewStyle().Foreground(lipgloss.Color("153")).Background(lipgloss.Color("234")).PaddingLeft(1).PaddingRight(1)
	styleCodeBorder   = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	styleInlineCode   = lipgloss.NewStyle().Foreground(lipgloss.Color("153"))
	styleHeader1      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("255"))
	styleHeader2      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("252"))
	styleHeader3      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("249"))
	styleBold         = lipgloss.NewStyle().Bold(true)
	styleItalic       = lipgloss.NewStyle().Italic(true)

	reCodeFence  = regexp.MustCompile("(?s)```[^\n]*\n(.*?)```")
	reInlineCode = regexp.MustCompile("`([^`]+)`")
	reBold       = regexp.MustCompile(`\*\*(.+?)\*\*|__(.+?)__`)
	reItalic     = regexp.MustCompile(`\*([^*]+)\*|_([^_]+)_`)
)

// Options controls how a message is rendered.
type Options struct {
	Width         int
	ExpandedTools map[string]bool // set of tool call IDs that are expanded
}

// RenderMarkdown applies basic terminal markdown formatting to assistant text.
// It handles fenced code blocks, headers, bold, italic, and inline code.
func RenderMarkdown(text string, width int) string {
	// Split on fenced code blocks to process them separately.
	parts := reCodeFence.Split(text, -1)
	matches := reCodeFence.FindAllStringSubmatch(text, -1)

	var sb strings.Builder
	for i, part := range parts {
		// Render non-code text line by line.
		for _, line := range strings.Split(part, "\n") {
			rendered := renderMarkdownLine(line, width)
			sb.WriteString(rendered)
			sb.WriteByte('\n')
		}
		// Insert the code block if one follows this part.
		if i < len(matches) {
			code := strings.TrimRight(matches[i][1], "\n")
			border := styleCodeBorder.Render("│")
			for _, codeLine := range strings.Split(code, "\n") {
				sb.WriteString(border + " " + styleCodeBlock.Render(codeLine))
				sb.WriteByte('\n')
			}
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderMarkdownLine applies formatting to a single non-code line.
func renderMarkdownLine(line string, width int) string {
	// Horizontal rule.
	if strings.TrimSpace(line) == "---" || strings.TrimSpace(line) == "***" {
		n := width
		if n <= 0 {
			n = 40
		}
		return styleDim.Render(strings.Repeat("─", n))
	}
	// Headers.
	if strings.HasPrefix(line, "### ") {
		return styleHeader3.Render(line[4:])
	}
	if strings.HasPrefix(line, "## ") {
		return styleHeader2.Render(line[3:])
	}
	if strings.HasPrefix(line, "# ") {
		return styleHeader1.Render(line[2:])
	}
	// Apply inline formatting: inline code → bold → italic.
	line = reInlineCode.ReplaceAllStringFunc(line, func(m string) string {
		inner := reInlineCode.FindStringSubmatch(m)
		if len(inner) < 2 {
			return m
		}
		return styleInlineCode.Render(inner[1])
	})
	line = reBold.ReplaceAllStringFunc(line, func(m string) string {
		sub := reBold.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		if sub[1] != "" {
			return styleBold.Render(sub[1])
		}
		return styleBold.Render(sub[2])
	})
	line = reItalic.ReplaceAllStringFunc(line, func(m string) string {
		sub := reItalic.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		if sub[1] != "" {
			return styleItalic.Render(sub[1])
		}
		return styleItalic.Render(sub[2])
	})
	return line
}

// userPromptMarker is the ❯ prefix with fg color 239, resetting only the
// foreground (\x1b[39m) so the outer background style persists after it.
const userPromptMarker = "\x1b[38;5;239m❯\x1b[39m"

// UserText renders a user text block with ❯ prefix and subtle background.
// Each line is rendered individually to avoid trailing reset codes appearing
// as a separate viewport line.
func UserText(text string, width int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	style := lipgloss.NewStyle().Background(lipgloss.Color("237"))
	if width > 1 {
		style = style.Width(width - 1) // -1 prevents trailing reset from overflowing to next terminal row
	}
	for i, line := range lines {
		if i == 0 {
			lines[i] = style.Render(userPromptMarker + " " + line)
		} else {
			lines[i] = style.Render("  " + line)
		}
	}
	return strings.Join(lines, "\n")
}

// AssistantText renders an assistant text block with ● prefix and 2-space indent.
func AssistantText(text string, width int) string {
	innerWidth := width
	if width > 2 {
		innerWidth = width - 2
	}
	rendered := RenderMarkdown(text, innerWidth)
	if innerWidth > 0 {
		rendered = wrap.String(rendered, innerWidth)
	}
	lines := strings.Split(rendered, "\n")
	var sb strings.Builder
	for i, line := range lines {
		if i == 0 {
			sb.WriteString("● " + line)
		} else {
			sb.WriteString("  " + line)
		}
		if i < len(lines)-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// InterruptLine renders a collapsed interrupt notice as a single dim line.
func InterruptLine(ib session.InterruptBlock) string {
	bullet := styleDim.Render("⏺")
	return bullet + " " + styleDim.Render("interrupted")
}

// InterruptExpanded renders the interrupt header plus ⎿-prefixed detail line.
func InterruptExpanded(ib session.InterruptBlock) string {
	header := InterruptLine(ib)
	return header + "\n  " + styleDim.Render("⎿") + "  " + styleDim.Render(ib.Text)
}

// SkillLine renders a collapsed skill injection as a single line.
func SkillLine(sk session.SkillBlock) string {
	bullet := styleBulletSkill.Render("⏺")
	name := styleToolName.Render("Skill") + "("+sk.Name+")"
	return bullet + " " + name
}

// SkillExpanded renders the skill header plus ⎿-prefixed content lines.
func SkillExpanded(sk session.SkillBlock) string {
	header := SkillLine(sk)
	content := strings.TrimRight(sk.Content, "\n")
	var b strings.Builder
	b.WriteString(header)
	for i, line := range strings.Split(content, "\n") {
		b.WriteString("\n")
		if i == 0 {
			b.WriteString("  " + styleDim.Render("⎿") + "  " + line)
		} else {
			b.WriteString("     " + line)
		}
	}
	return b.String()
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
				sb.WriteString(AssistantText(b.Text, opts.Width))
				sb.WriteString("\n")
			}
		case session.ToolCall:
			if b.Name == "Skill" {
				break // SkillBlock in the user message already represents this
			}
			if opts.ExpandedTools[b.ID] {
				sb.WriteString(ToolExpanded(b, opts.Width))
			} else {
				sb.WriteString(ToolLine(b, opts.Width))
			}
			sb.WriteString("\n")
		case session.SkillBlock:
			if opts.ExpandedTools[b.ID] {
				sb.WriteString(SkillExpanded(b))
			} else {
				sb.WriteString(SkillLine(b))
			}
			sb.WriteString("\n")
		case session.InterruptBlock:
			if opts.ExpandedTools[b.ID] {
				sb.WriteString(InterruptExpanded(b))
			} else {
				sb.WriteString(InterruptLine(b))
			}
			sb.WriteString("\n")
		}
	}

	return sb.String()
}
