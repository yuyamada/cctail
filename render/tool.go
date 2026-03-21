package render

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/yuyamada/cctail/session"
)

var (
	styleBulletOk      = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	styleBulletErr     = lipgloss.NewStyle().Foreground(lipgloss.Color("174"))
	styleBulletPending = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleBulletSkill   = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	styleToolName      = lipgloss.NewStyle().Bold(true)
	styleDim           = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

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
func ToolLine(tc session.ToolCall, width int) string {
	// width is reserved for future line-wrapping; unused now
	var bullet string
	if tc.Result == nil {
		bullet = styleBulletPending.Render("⏺")
	} else if tc.Result.IsError {
		bullet = styleBulletErr.Render("⏺")
	} else {
		bullet = styleBulletOk.Render("⏺")
	}

	args := extractArgs(tc.Input)
	name := styleToolName.Render(tc.Name)
	argsStr := styleDim.Render("(" + args + ")")
	return bullet + " " + name + argsStr
}

// ToolExpanded renders the tool call header plus │-prefixed output lines.
func ToolExpanded(tc session.ToolCall, width int) string {
	// width passed to ToolLine for future use
	header := ToolLine(tc, width)
	if tc.Result == nil {
		return header
	}
	content := strings.TrimRight(tc.Result.Content, "\n")
	var sb strings.Builder
	sb.WriteString(header)
	for i, line := range strings.Split(content, "\n") {
		sb.WriteString("\n")
		if i == 0 {
			sb.WriteString("  " + styleDim.Render("⎿") + "  " + line)
		} else {
			sb.WriteString("     " + line)
		}
	}
	return sb.String()
}
