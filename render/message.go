package render

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/yuyamada/cctail/session"
)

var (
	stylePromptMarker = lipgloss.NewStyle().Foreground(lipgloss.Color("246"))
	styleTag          = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	styleCodeBlock    = lipgloss.NewStyle().Foreground(lipgloss.Color("153")).Background(lipgloss.Color("234")).PaddingLeft(1).PaddingRight(1)
	styleCodeBorder   = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	styleInlineCode   = lipgloss.NewStyle().Foreground(lipgloss.Color("153"))
	styleHeader1      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("255"))
	styleHeader2      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("252"))
	styleHeader3      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("249"))
	styleBold         = lipgloss.NewStyle().Bold(true)
	styleItalic       = lipgloss.NewStyle().Italic(true)

	reTag        = regexp.MustCompile(`</?[a-zA-Z][a-zA-Z0-9_:-]*(?:\s[^>]*)?>`)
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

// highlightTags applies a muted color to XML-like tags in text.
func highlightTags(text string) string {
	return reTag.ReplaceAllStringFunc(text, func(tag string) string {
		return styleTag.Render(tag)
	})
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

// UserText renders a user text block with ❯ prefix, gray background, and tag highlighting.
func UserText(text string, width int) string {
	text = highlightTags(text)
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if i == 0 {
			lines[i] = stylePromptMarker.Render("❯") + " " + line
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

// SkillLine renders a collapsed skill injection as a single line.
func SkillLine(sk session.SkillBlock) string {
	bullet := styleBulletSkill.Render("⏺")
	name := styleToolName.Render("Skill") + styleDim.Render("("+sk.Name+")")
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
				sb.WriteString(RenderMarkdown(b.Text, opts.Width))
				sb.WriteString("\n")
			}
		case session.ToolCall:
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
		}
	}

	return sb.String()
}
