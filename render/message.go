package render

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
	"github.com/muesli/reflow/wrap"
	"github.com/yuyamada/cctail/session"
)

var (
	styleInlineCode  = lipgloss.NewStyle().Foreground(lipgloss.Color("153"))
	styleHeader1     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("255"))
	styleHeader2     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("252"))
	styleHeader3     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("249"))
	styleBold        = lipgloss.NewStyle().Bold(true)
	styleItalic      = lipgloss.NewStyle().Italic(true)
	styleTableHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("255"))
	styleTableBorder  = lipgloss.NewStyle()

	reCodeFence  = regexp.MustCompile("(?s)```([^\n]*)\n(.*?)```")
	reInlineCode = regexp.MustCompile("`([^`]+)`")
	reBold       = regexp.MustCompile(`\*\*(.+?)\*\*|__(.+?)__`)
	reItalic     = regexp.MustCompile(`\*([^*]+)\*|_([^_]+)_`)
	reLink       = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
)

// Options controls how a message is rendered.
type Options struct {
	Width         int
	ExpandedTools map[string]bool // set of tool call IDs that are expanded
	RootDir       string          // project root for relativizing file paths (empty = absolute)
	Depth         int             // nesting depth for sub-agent inline rendering (0 = top-level)
}

// AgentBorderColor returns the ▌ border color for a parent Agent ToolCall.
func AgentBorderColor(tc session.ToolCall) lipgloss.Color {
	switch {
	case tc.Result == nil:
		return "246" // pending gray
	case tc.Result.IsError:
		return "174" // error red
	default:
		return "114" // ok green
	}
}

// RenderMarkdown applies basic terminal markdown formatting to assistant text.
// It handles fenced code blocks, tables, headers, bold, italic, and inline code.
func RenderMarkdown(text string, width int) string {
	// Split on fenced code blocks to process them separately.
	parts := reCodeFence.Split(text, -1)
	matches := reCodeFence.FindAllStringSubmatch(text, -1)

	var sb strings.Builder
	for i, part := range parts {
		// Render non-code text, treating tables as multi-line blocks.
		sb.WriteString(renderMarkdownSegment(part, width))
		// Insert the code block if one follows this part.
		if i < len(matches) {
			lang := strings.TrimSpace(matches[i][1])
			code := strings.TrimRight(matches[i][2], "\n")
			charLines := highlightCodeLines(lang, code)
			for _, chars := range charLines {
				sb.WriteString(renderCharsPlain(chars))
				sb.WriteByte('\n')
			}
		}
	}
	return strings.Trim(sb.String(), "\n")
}

// renderMarkdownSegment processes a non-code text segment, collecting consecutive
// table rows into blocks before rendering them, and handling all other lines normally.
func renderMarkdownSegment(text string, width int) string {
	var sb strings.Builder
	lines := strings.Split(text, "\n")
	i := 0
	for i < len(lines) {
		line := lines[i]
		if isTableRow(line) {
			// Collect all consecutive table lines.
			tableLines := []string{line}
			for i+1 < len(lines) && isTableRow(lines[i+1]) {
				i++
				tableLines = append(tableLines, lines[i])
			}
			sb.WriteString(renderTable(tableLines, width))
			sb.WriteByte('\n')
		} else {
			sb.WriteString(renderMarkdownLine(line, width))
			sb.WriteByte('\n')
		}
		i++
	}
	return sb.String()
}

// isTableRow returns true if line looks like a markdown table row (starts and ends with |).
func isTableRow(line string) bool {
	t := strings.TrimSpace(line)
	return len(t) >= 2 && strings.HasPrefix(t, "|") && strings.HasSuffix(t, "|")
}

// parseTableRow splits a markdown table row into trimmed cell strings.
func parseTableRow(line string) []string {
	t := strings.TrimSpace(line)
	t = t[1 : len(t)-1] // strip leading and trailing |
	parts := strings.Split(t, "|")
	cells := make([]string, len(parts))
	for i, p := range parts {
		cells[i] = strings.TrimSpace(p)
	}
	return cells
}

// isSeparatorRow returns true if all cells contain only dashes and colons (alignment row).
func isSeparatorRow(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, cell := range cells {
		if !strings.Contains(cell, "-") {
			return false
		}
		if strings.Trim(cell, "-: ") != "" {
			return false
		}
	}
	return true
}

// renderTable renders a slice of markdown table lines as an aligned terminal table.
// maxWidth constrains total width; columns are capped and long cells truncated with "…".
func renderTable(lines []string, maxWidth int) string {
	// Find the separator row index (e.g. |---|---|).
	sepIdx := -1
	for i, line := range lines {
		if isSeparatorRow(parseTableRow(line)) {
			sepIdx = i
			break
		}
	}

	type tableRow struct {
		cells    []string
		isHeader bool
	}

	// Parse rows, skipping the separator.
	var rows []tableRow
	for i, line := range lines {
		if i == sepIdx {
			continue
		}
		rows = append(rows, tableRow{
			cells:    parseTableRow(line),
			isHeader: sepIdx > 0 && i < sepIdx,
		})
	}
	if len(rows) == 0 {
		return strings.Join(lines, "\n")
	}

	// Determine column count.
	numCols := 0
	for _, row := range rows {
		if len(row.cells) > numCols {
			numCols = len(row.cells)
		}
	}

	// Calculate max visual width per column (runewidth handles CJK double-width chars).
	colWidths := make([]int, numCols)
	for _, row := range rows {
		for j, cell := range row.cells {
			if j < numCols {
				if w := runewidth.StringWidth(cell); w > colWidths[j] {
					colWidths[j] = w
				}
			}
		}
	}

	// Cap column widths so the total table fits within maxWidth.
	// Total width = (numCols+1) border chars + numCols*2 spaces + sum(colWidths).
	// Strategy: use natural (content) widths if they fit within maxWidth.
	// Only distribute cuts across columns when the natural total would overflow.
	if maxWidth > 0 && numCols > 0 {
		overhead := numCols*3 + 1
		budget := maxWidth - overhead

		// Compute natural total width.
		naturalTotal := 0
		for _, w := range colWidths {
			naturalTotal += w
		}

		if budget > 0 && naturalTotal > budget {
			// Natural widths overflow — distribute the budget proportionally,
			// giving each column at least 3 chars.
			maxColWidth := budget / numCols
			if maxColWidth < 3 {
				maxColWidth = 3
			}
			for j := range colWidths {
				if colWidths[j] > maxColWidth {
					colWidths[j] = maxColWidth
				}
			}
		}
		// If naturalTotal <= budget, keep natural widths (no capping needed).
	}

	border := styleTableBorder.Render("│")

	// Build a horizontal rule for a given left/mid/right corner set.
	hRule := func(left, mid, right string) string {
		var parts []string
		for _, w := range colWidths {
			parts = append(parts, strings.Repeat("─", w+2))
		}
		return styleTableBorder.Render(left + strings.Join(parts, mid) + right)
	}

	// cellDisplayLines renders inline markdown on the full cell text first,
	// then wraps the ANSI-coded result (reflow is ANSI-aware), and finally
	// pads each line to colWidth. Header cells get styleTableHeader applied.
	cellDisplayLines := func(cell string, colWidth int, isHeader bool) []string {
		formatted := renderMarkdownLine(cell, 0)
		var lines []string
		if colWidth > 0 {
			lines = strings.Split(wrap.String(formatted, colWidth), "\n")
		} else {
			lines = []string{formatted}
		}
		result := make([]string, len(lines))
		for i, line := range lines {
			// Strip ANSI codes for visual width calculation, then pad.
			vw := runewidth.StringWidth(ansi.Strip(line))
			padding := strings.Repeat(" ", colWidth-vw)
			if isHeader {
				result[i] = styleTableHeader.Render(ansi.Strip(line) + padding)
			} else {
				result[i] = line + padding
			}
		}
		return result
	}

	var sb strings.Builder
	// Top border.
	sb.WriteString(hRule("┌", "┬", "┐"))
	for rowIdx, row := range rows {
		// Pre-compute wrapped+formatted lines for every cell in this row.
		cells := make([][]string, numCols)
		maxLines := 1
		for j := 0; j < numCols; j++ {
			cell := ""
			if j < len(row.cells) {
				cell = row.cells[j]
			}
			cells[j] = cellDisplayLines(cell, colWidths[j], row.isHeader)
			if len(cells[j]) > maxLines {
				maxLines = len(cells[j])
			}
		}

		// Render each display line of the row.
		for lineIdx := 0; lineIdx < maxLines; lineIdx++ {
			sb.WriteByte('\n')
			sb.WriteString(border)
			for j := 0; j < numCols; j++ {
				var line string
				switch {
				case lineIdx < len(cells[j]):
					line = cells[j][lineIdx]
				case row.isHeader:
					line = styleTableHeader.Render(strings.Repeat(" ", colWidths[j]))
				default:
					line = strings.Repeat(" ", colWidths[j])
				}
				sb.WriteString(" " + line + " ")
				sb.WriteString(border)
			}
		}

		// Emit a row separator after every row except the last.
		if rowIdx < len(rows)-1 && (!row.isHeader || !rows[rowIdx+1].isHeader) {
			sb.WriteByte('\n')
			sb.WriteString(hRule("├", "┼", "┤"))
		}
	}
	// Bottom border.
	sb.WriteByte('\n')
	sb.WriteString(hRule("└", "┴", "┘"))
	return sb.String()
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
	line = reLink.ReplaceAllStringFunc(line, func(m string) string {
		sub := reLink.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		return sub[2] // URL only, matching Claude Code behavior
	})
	return line
}

// userPromptMarker is the ❯ prefix with fg color 239, resetting only the
// foreground (\x1b[39m) so the outer background style persists after it.
const userPromptMarker = "\x1b[38;5;239m❯\x1b[39m"

// UserText renders a user text block with ❯ prefix and subtle background.
// Long original lines are pre-wrapped with a 2-space hanging indent so that
// continuation lines align under the text (not the ❯ marker).
func UserText(text string, width int) string {
	origLines := strings.Split(strings.TrimRight(ExpandTabs(text), "\n"), "\n")
	bgStyle := lipgloss.NewStyle().Background(lipgloss.Color("237"))
	bgWidth := width - 1
	if bgWidth > 0 {
		bgStyle = bgStyle.Width(bgWidth)
	}
	// Available content width after the 2-char visual prefix ("❯ " or "  ").
	contentWidth := bgWidth - 2

	var result []string
	first := true
	for _, origLine := range origLines {
		var pieces []string
		if contentWidth > 0 {
			pieces = strings.Split(wrap.String(origLine, contentWidth), "\n")
		} else {
			pieces = []string{origLine}
		}
		for _, p := range pieces {
			if first {
				result = append(result, bgStyle.Render(userPromptMarker+" "+p))
				first = false
			} else {
				result = append(result, bgStyle.Render("  "+p))
			}
		}
	}
	return strings.Join(result, "\n")
}

// CommandLine renders a local Claude Code command (e.g. /clear) with ❯ prefix
// and gray background, matching UserText visually but with a dim command name.
func CommandLine(cb session.CommandBlock, width int) string {
	bgStyle := lipgloss.NewStyle().Background(lipgloss.Color("237"))
	bgWidth := width - 1
	if bgWidth > 0 {
		bgStyle = bgStyle.Width(bgWidth)
	}
	name := styleDim.Render(cb.Name)
	return bgStyle.Render(userPromptMarker + " " + name)
}

// AssistantText renders an assistant text block with ● prefix and 2-space indent.
func AssistantText(text string, width int) string {
	innerWidth := width
	if width > 2 {
		innerWidth = width - 2
	}
	rendered := RenderMarkdown(ExpandTabs(text), innerWidth)
	// Wrap line-by-line, skipping table rows (box-drawing chars) to avoid breaking them.
	if innerWidth > 0 {
		var wrappedLines []string
		for _, line := range strings.Split(rendered, "\n") {
			if strings.ContainsAny(line, "│┌└├┤┼┬┴┐┘") {
				wrappedLines = append(wrappedLines, line)
			} else {
				wrappedLines = append(wrappedLines, wrap.String(line, innerWidth))
			}
		}
		rendered = strings.Join(wrappedLines, "\n")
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

// TokenUsageLine renders a dim token usage summary for an assistant turn.
// "in:" shows the full context size (input + cache_read + cache_creation)
// because Claude Code uses prompt caching for nearly all input.
// Returns "" when both counts are zero.
func TokenUsageLine(u session.Usage) string {
	ctx := u.ContextTokens()
	if ctx == 0 && u.OutputTokens == 0 {
		return ""
	}
	text := fmt.Sprintf("  in:%s out:%s", fmtK(ctx), fmtK(u.OutputTokens))
	return styleDim.Render(text)
}

// fmtK formats a number compactly: 1234 → "1.2k", 500 → "500".
func fmtK(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprintf("%d", n)
}

// InterruptLine renders an interrupt notice as a single ⎿ Interrupted line.
func InterruptLine(ib session.InterruptBlock) string {
	return "  " + styleDim.Render("⎿") + "  " + styleDim.Render("Interrupted")
}

// SkillLine renders the skill header as a single line (used as the header
// inside SkillExpanded as well).
func SkillLine(sk session.SkillBlock) string {
	bullet := styleBulletSkill.Render("⏺")
	name := styleToolName.Render("Skill") + "(" + sk.Name + ")"
	return bullet + " " + name
}

// SkillCollapsedPreview renders a skill as a header line plus a line-count
// hint so the user knows it can be expanded with "o".
func SkillCollapsedPreview(sk session.SkillBlock) string {
	header := SkillLine(sk)
	n := strings.Count(strings.TrimRight(sk.Content, "\n"), "\n") + 1
	hint := "\n" + styleDim.Render(fmt.Sprintf("   … +%d lines (press o to expand)", n))
	return header + hint
}

// SkillExpanded renders the skill header plus ⎿-prefixed content lines.
// width is used to pre-wrap long output lines with a hanging indent.
func SkillExpanded(sk session.SkillBlock, width int) string {
	header := SkillLine(sk)
	content := strings.TrimRight(sk.Content, "\n")
	var b strings.Builder
	b.WriteString(header)
	for i, line := range strings.Split(content, "\n") {
		b.WriteString("\n")
		if i == 0 {
			// "  ⎿  " = 7 visual chars; wrap content at width-7
			pieces := wrapPieces(line, width-7)
			b.WriteString("  " + styleDim.Render("⎿") + "  " + pieces[0])
			for _, p := range pieces[1:] {
				b.WriteString("\n       " + p)
			}
		} else {
			// "     " = 5 visual chars; wrap content at width-5
			pieces := wrapPieces(line, width-5)
			b.WriteString("     " + pieces[0])
			for _, p := range pieces[1:] {
				b.WriteString("\n     " + p)
			}
		}
	}
	return b.String()
}

// wrapPieces wraps s at contentWidth and returns the resulting pieces.
// Returns []string{s} if contentWidth is 0 or negative (no wrap).
func wrapPieces(s string, contentWidth int) []string {
	if contentWidth <= 0 {
		return []string{s}
	}
	return strings.Split(wrap.String(s, contentWidth), "\n")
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
				if b.Name == "Agent" && b.SubSession != nil {
					// Agent with sub-session: show header only (no result),
					// then render sub-session content inline with border.
					sb.WriteString(ToolLine(b, opts.Width, opts.RootDir))
					sb.WriteString("\n")
					childOpts := Options{
						Width:         opts.Width - IndentWidth,
						ExpandedTools: opts.ExpandedTools,
						RootDir:       opts.RootDir,
						Depth:         opts.Depth + 1,
					}
					for _, childMsg := range b.SubSession.Messages {
						childRendered := Message(childMsg, childOpts)
						if childRendered != "" {
							sb.WriteString(IndentBlock(childRendered, opts.Depth+1, AgentBorderColor(b)))
						}
					}
					// "⎿ Result" label after sub-session content, at the parent level.
					if b.Result != nil {
						label := "  " + styleDim.Render("⎿") + "  " + styleDim.Render("Result") + "\n"
						sb.WriteString(label)
					}
					} else {
					sb.WriteString(ToolExpanded(b, opts.Width, opts.RootDir, 0))
					sb.WriteString("\n")
				}
			} else {
				sb.WriteString(ToolCollapsedPreview(b, opts.Width, opts.RootDir))
				sb.WriteString("\n")
			}
		case session.SkillBlock:
			if opts.ExpandedTools[b.ID] {
				sb.WriteString(SkillExpanded(b, opts.Width))
			} else {
				sb.WriteString(SkillCollapsedPreview(b))
			}
			sb.WriteString("\n")
		case session.InterruptBlock:
			sb.WriteString(InterruptLine(b))
			sb.WriteString("\n")
		case session.CommandBlock:
			sb.WriteString(CommandLine(b, opts.Width))
			sb.WriteString("\n")
		default:
			// Unknown block type: show a 3-line collapsed preview so future
			// API additions are visible rather than silently dropped.
			typeName := fmt.Sprintf("%T", b)
			content := fmt.Sprintf("%v", b)
			lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
			header := styleBulletPending.Render("⏺") + " " + styleToolName.Render("Unknown") + "(" + typeName + ")"
			var ubSB strings.Builder
			ubSB.WriteString(header)
			shown := previewLineCount
			if shown > len(lines) {
				shown = len(lines)
			}
			for i := 0; i < shown; i++ {
				ubSB.WriteString("\n")
				if i == 0 {
					ubSB.WriteString("  " + styleDim.Render("⎿") + "  " + lines[i])
				} else {
					ubSB.WriteString("     " + lines[i])
				}
			}
			if len(lines) > previewLineCount {
				remaining := len(lines) - previewLineCount
				ubSB.WriteString("\n" + styleDim.Render(fmt.Sprintf("   … +%d lines", remaining)))
			}
			sb.WriteString(ubSB.String())
			sb.WriteString("\n")
		}
	}

	return sb.String()
}
