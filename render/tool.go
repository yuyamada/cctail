package render

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/reflow/wrap"
	"github.com/yuyamada/cctail/session"
)

var (
	styleBulletOk      = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	styleBulletErr     = lipgloss.NewStyle().Foreground(lipgloss.Color("174"))
	styleBulletPending = lipgloss.NewStyle().Foreground(lipgloss.Color("246"))
	styleBulletSkill   = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	styleToolName      = lipgloss.NewStyle().Bold(true)
	styleDim           = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

// expandAffordance returns a dim "[+]" or "[-]" suffix, or "" when there is no
// content to expand (e.g. an in-flight tool with no result yet).
func expandAffordance(expanded bool, hasContent bool) string {
	if !hasContent {
		return ""
	}
	if expanded {
		return styleDim.Render(" [-]")
	}
	return styleDim.Render(" [+]")
}

// extractArgs extracts a human-readable argument representation from the JSON input.
func extractArgs(input json.RawMessage) string {
	if len(input) == 0 {
		return ""
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(input, &m); err != nil {
		return ""
	}

	getString := func(key string) (string, bool) {
		v, ok := m[key]
		if !ok {
			return "", false
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return "", false
		}
		return s, true
	}

	trunc := func(s string, n int) string {
		if len([]rune(s)) <= n {
			return s
		}
		return string([]rune(s)[:n-1]) + "…"
	}

	if v, ok := getString("file_path"); ok {
		return trunc(v, 60)
	}
	if v, ok := getString("command"); ok {
		return trunc(v, 60)
	}
	if v, ok := getString("pattern"); ok {
		arg := trunc(v, 40)
		if p, ok := getString("path"); ok {
			suffix := " in " + p
			if len([]rune(arg+suffix)) > 60 {
				suffix = " in " + trunc(p, 60-len([]rune(arg))-4)
			}
			arg += suffix
		}
		return arg
	}
	if v, ok := getString("query"); ok {
		return trunc(v, 60)
	}

	// Fallback: sort keys alphabetically, take first string value
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v, ok := getString(k); ok {
			return trunc(v, 60)
		}
	}
	return ""
}

// ToolLine renders a single collapsed (or in-flight) tool call line.
// expanded controls the [+]/[-] affordance suffix.
// Long lines are pre-wrapped with a 2-space hanging indent.
func ToolLine(tc session.ToolCall, width int, expanded bool) string {
	var bullet string
	switch {
	case tc.Result == nil:
		bullet = styleBulletPending.Render("⏺")
	case tc.Result.IsError:
		bullet = styleBulletErr.Render("⏺")
	default:
		bullet = styleBulletOk.Render("⏺")
	}

	args := extractArgs(tc.Input)
	name := styleToolName.Render(tc.Name)
	argsStr := "(" + args + ")"
	line := bullet + " " + name + argsStr + expandAffordance(expanded, tc.Result != nil)

	if width <= 2 {
		return line
	}
	// Wrap at width; add 2-space hanging indent (visual width of "⏺ " = 2).
	wrapped := wrap.String(line, width)
	parts := strings.Split(wrapped, "\n")
	if len(parts) <= 1 {
		return line
	}
	for i := 1; i < len(parts); i++ {
		parts[i] = "  " + parts[i]
	}
	return strings.Join(parts, "\n")
}

const previewLineCount = 3

// ToolCollapsedPreview renders the tool header plus up to previewLineCount lines
// of result as a preview. If the result has more lines, a dim "… +N lines" hint
// is appended. When tc.Result is nil (in-flight) or empty, only the header is shown.
func ToolCollapsedPreview(tc session.ToolCall, width int) string {
	var bullet string
	switch {
	case tc.Result == nil:
		bullet = styleBulletPending.Render("⏺")
	case tc.Result.IsError:
		bullet = styleBulletErr.Render("⏺")
	default:
		bullet = styleBulletOk.Render("⏺")
	}

	args := extractArgs(tc.Input)
	name := styleToolName.Render(tc.Name)
	argsStr := "(" + args + ")"
	header := bullet + " " + name + argsStr

	if width > 2 {
		wrapped := wrap.String(header, width)
		parts := strings.Split(wrapped, "\n")
		if len(parts) > 1 {
			for i := 1; i < len(parts); i++ {
				parts[i] = "  " + parts[i]
			}
			header = strings.Join(parts, "\n")
		}
	}

	if tc.Result == nil {
		return header
	}

	content := strings.TrimRight(tc.Result.Content, "\n")
	if content == "" {
		return header
	}

	lines := strings.Split(content, "\n")
	shown := previewLineCount
	if shown > len(lines) {
		shown = len(lines)
	}

	var sb strings.Builder
	sb.WriteString(header)
	for i := 0; i < shown; i++ {
		sb.WriteString("\n")
		if i == 0 {
			pieces := wrapPieces(lines[i], width-7)
			sb.WriteString("  " + styleDim.Render("⎿") + "  " + pieces[0])
			for _, p := range pieces[1:] {
				sb.WriteString("\n       " + p)
			}
		} else {
			pieces := wrapPieces(lines[i], width-5)
			sb.WriteString("     " + pieces[0])
			for _, p := range pieces[1:] {
				sb.WriteString("\n     " + p)
			}
		}
	}

	remaining := len(lines) - shown
	if remaining > 0 {
		sb.WriteString("\n")
		sb.WriteString(styleDim.Render(fmt.Sprintf("   … +%d lines", remaining)))
	}

	return sb.String()
}

// ToolExpanded renders the tool call header plus ⎿-prefixed output lines.
// Long output lines are pre-wrapped with a hanging indent.
func ToolExpanded(tc session.ToolCall, width int) string {
	header := ToolLine(tc, width, true)
	if tc.Result == nil {
		return header
	}
	content := strings.TrimRight(tc.Result.Content, "\n")
	var sb strings.Builder
	sb.WriteString(header)
	for i, line := range strings.Split(content, "\n") {
		sb.WriteString("\n")
		if i == 0 {
			// "  ⎿  " = 7 visual chars; wrap content at width-7, indent continuation by 7
			pieces := wrapPieces(line, width-7)
			sb.WriteString("  " + styleDim.Render("⎿") + "  " + pieces[0])
			for _, p := range pieces[1:] {
				sb.WriteString("\n       " + p)
			}
		} else {
			// "     " = 5 visual chars; wrap content at width-5, indent continuation by 5
			pieces := wrapPieces(line, width-5)
			sb.WriteString("     " + pieces[0])
			for _, p := range pieces[1:] {
				sb.WriteString("\n     " + p)
			}
		}
	}
	return sb.String()
}
