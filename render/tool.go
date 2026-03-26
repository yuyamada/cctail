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
	styleAddPrefix     = lipgloss.NewStyle().Foreground(lipgloss.Color("114")).Background(bgAdd)
	styleDelPrefix     = lipgloss.NewStyle().Foreground(lipgloss.Color("174")).Background(bgDel)
)

// diffCacheEntry stores the cached result of buildEditDiff for a ToolCall.
type diffCacheEntry struct {
	lines    []diffLine
	filePath string
	oldText  string
	newText  string
}

var diffCache = map[string]diffCacheEntry{}

// ResetDiffCache clears the diff computation cache. Exported for testing.
func ResetDiffCache() {
	diffCache = map[string]diffCacheEntry{}
}

// truncRunes truncates s to at most n runes, appending "…" if truncated.
func truncRunes(s string, n int) string {
	if len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// displayToolName returns the display name for a tool, mapping internal names
// to the labels Claude Code shows in its UI (e.g. "Edit" → "Update").
// MCP tool names (mcp__server__tool) are rendered as "server › tool".
func displayToolName(name string) string {
	if name == "Edit" {
		return "Update"
	}
	if strings.HasPrefix(name, "mcp__") {
		inner := name[5:] // strip "mcp__"
		if idx := strings.Index(inner, "__"); idx >= 0 {
			return inner[:idx] + " › " + inner[idx+2:]
		}
		return inner
	}
	return name
}

// extractMCPArgs formats MCP tool inputs as "key=value, …" pairs.
// MCP tools have arbitrary schemas, so we show all string-valued keys
// sorted alphabetically — more useful than just picking the first value.
func extractMCPArgs(input json.RawMessage) string {
	if len(input) == 0 {
		return ""
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(input, &m); err != nil {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		var s string
		if err := json.Unmarshal(m[k], &s); err != nil {
			continue
		}
		parts = append(parts, k+"="+truncRunes(s, 20))
	}
	if len(parts) == 0 {
		return ""
	}
	return truncRunes(strings.Join(parts, ", "), 60)
}

// extractArgs extracts a human-readable argument representation from the JSON input.
// rootDir, if non-empty, is used to convert absolute file_path values to relative paths.
func extractArgs(input json.RawMessage, rootDir string) string {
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

	if v, ok := getString("file_path"); ok {
		if rootDir != "" && strings.HasPrefix(v, rootDir+"/") {
			v = v[len(rootDir)+1:]
		}
		return truncRunes(v, 60)
	}
	if v, ok := getString("command"); ok {
		return truncRunes(v, 60)
	}
	if v, ok := getString("pattern"); ok {
		arg := truncRunes(v, 40)
		if p, ok := getString("path"); ok {
			suffix := " in " + p
			if len([]rune(arg+suffix)) > 60 {
				suffix = " in " + truncRunes(p, 60-len([]rune(arg))-4)
			}
			arg += suffix
		}
		return arg
	}
	if v, ok := getString("query"); ok {
		return truncRunes(v, 60)
	}

	// Fallback: sort keys alphabetically, take first string value
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v, ok := getString(k); ok {
			return truncRunes(v, 60)
		}
	}
	return ""
}

// ToolLine renders a single tool call header line (bullet + name + args).
// Long lines are pre-wrapped with a 2-space hanging indent.
// rootDir, if non-empty, is used to display file paths relative to the project root.
func ToolLine(tc session.ToolCall, width int, rootDir string) string {
	var bullet string
	switch {
	case tc.Result == nil:
		bullet = styleBulletPending.Render("⏺")
	case tc.Result.IsError:
		bullet = styleBulletErr.Render("⏺")
	default:
		bullet = styleBulletOk.Render("⏺")
	}

	var args string
	if strings.HasPrefix(tc.Name, "mcp__") {
		args = extractMCPArgs(tc.Input)
	} else {
		args = extractArgs(tc.Input, rootDir)
	}
	name := styleToolName.Render(displayToolName(tc.Name))
	line := bullet + " " + name + "(" + args + ")"

	// Show sub-session indicator for Agent tool_use with linked sub-agent session.
	if tc.Name == "Agent" && tc.SubSession != nil {
		label := tc.SubSession.ShortID
		if tc.SubSession.AgentType != "" {
			label = tc.SubSession.AgentType
		}
		line += " " + styleDim.Render("["+label+"]")
	}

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

// ToolCollapsedPreview renders the tool header plus result lines as a preview.
// - nil result (in-flight): header only.
// - empty result: header + dim "No output" line.
// - ≤ previewLineCount lines: header + all lines (no truncation hint).
// - > previewLineCount lines: header + first previewLineCount lines + dim "… +N lines" hint.
func ToolCollapsedPreview(tc session.ToolCall, width int, rootDir string) string {
	header := ToolLine(tc, width, rootDir)

	if tc.Result == nil {
		return header
	}

	if (tc.Name == "Edit" || tc.Name == "Write") && !tc.Result.IsError {
		if diff, _, _, _ := buildEditDiff(tc); diff != nil {
			added, removed := diffStats(diff)
			ctx := diffWithContext(diff, 3)
			hint := ""
			if len(ctx) > 0 {
				hint = "\n" + styleDim.Render(fmt.Sprintf("   … +%d lines (press o to expand)", len(ctx)))
			}
			return header + "\n  " + styleDim.Render("⎿") + "  " + diffSummaryStr(added, removed) + hint
		}
	}

	content := ExpandTabs(strings.TrimRight(tc.Result.Content, "\n"))
	if content == "" {
		return header + "\n  " + styleDim.Render("⎿") + "  " + styleDim.Render("No output")
	}

	lines := strings.Split(content, "\n")
	shown := previewLineCount
	if tc.Name == "Read" || tc.Name == "Grep" {
		shown = 0
	}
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
		sb.WriteString(styleDim.Render(fmt.Sprintf("   … +%d lines (press o to expand)", remaining)))
	}

	return sb.String()
}

// parseEditArgs extracts old_string and new_string from an Edit tool's input JSON.
func parseEditArgs(input json.RawMessage) (oldStr, newStr string, ok bool) {
	if len(input) == 0 {
		return "", "", false
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(input, &m); err != nil {
		return "", "", false
	}
	getString := func(key string) (string, bool) {
		v, exists := m[key]
		if !exists {
			return "", false
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return "", false
		}
		return s, true
	}
	old, hasOld := getString("old_string")
	nw, hasNew := getString("new_string")
	if !hasOld || !hasNew {
		return "", "", false
	}
	return old, nw, true
}

// parseWriteContent extracts the content field from a Write tool's input JSON.
func parseWriteContent(input json.RawMessage) (string, bool) {
	if len(input) == 0 {
		return "", false
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(input, &m); err != nil {
		return "", false
	}
	v, exists := m["content"]
	if !exists {
		return "", false
	}
	var s string
	if err := json.Unmarshal(v, &s); err != nil {
		return "", false
	}
	return s, true
}

// ExpandTabs replaces tab characters with spaces aligned to 4-column tab stops.
// Each line's column count resets at '\n'.
func ExpandTabs(s string) string {
	if !strings.ContainsRune(s, '\t') {
		return s
	}
	var b strings.Builder
	col := 0
	for _, r := range s {
		switch r {
		case '\t':
			spaces := 4 - (col % 4)
			b.WriteString(strings.Repeat(" ", spaces))
			col += spaces
		case '\n':
			b.WriteRune(r)
			col = 0
		default:
			b.WriteRune(r)
			col++
		}
	}
	return b.String()
}

// buildEditDiff returns the raw diff lines, file path, old text, and new text
// for an Edit or Write tool call. Returns nil lines if the input cannot be parsed.
// Tabs are expanded to spaces so that wrap and char-index calculations use
// visual column widths.
func buildEditDiff(tc session.ToolCall) (lines []diffLine, filePath, oldText, newText string) {
	if cached, ok := diffCache[tc.ID]; ok {
		return cached.lines, cached.filePath, cached.oldText, cached.newText
	}
	var entry diffCacheEntry
	switch tc.Name {
	case "Edit":
		old, nw, ok := parseEditArgs(tc.Input)
		if !ok {
			return nil, "", "", ""
		}
		fp := extractFilePath(tc.Input)
		old, nw = ExpandTabs(old), ExpandTabs(nw)
		entry = diffCacheEntry{computeLineDiff(old, nw), fp, old, nw}
	case "Write":
		content, ok := parseWriteContent(tc.Input)
		if !ok {
			return nil, "", "", ""
		}
		fp := extractFilePath(tc.Input)
		content = ExpandTabs(content)
		ls := splitLines(content)
		result := make([]diffLine, len(ls))
		for i, line := range ls {
			result[i] = diffLine{op: opInsert, text: line, newLine: i + 1}
		}
		entry = diffCacheEntry{result, fp, "", content}
	default:
		return nil, "", "", ""
	}
	diffCache[tc.ID] = entry
	return entry.lines, entry.filePath, entry.oldText, entry.newText
}

// extractFilePath returns the file_path field from a tool's input JSON.
func extractFilePath(input json.RawMessage) string {
	if len(input) == 0 {
		return ""
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(input, &m); err != nil {
		return ""
	}
	v, ok := m["file_path"]
	if !ok {
		return ""
	}
	var s string
	if err := json.Unmarshal(v, &s); err != nil {
		return ""
	}
	return s
}

// diffSummaryStr returns a human-readable summary of diff stats.
func diffSummaryStr(added, removed int) string {
	if added == 0 && removed == 0 {
		return "No changes"
	}
	pluralLine := func(n int) string {
		if n == 1 {
			return "1 line"
		}
		return fmt.Sprintf("%d lines", n)
	}
	switch {
	case added > 0 && removed > 0:
		return fmt.Sprintf("Added %s / Removed %s", pluralLine(added), pluralLine(removed))
	case added > 0:
		return "Added " + pluralLine(added)
	default:
		return "Removed " + pluralLine(removed)
	}
}

// renderDiffLines formats diff lines with intra-line diff highlighting (syntax fg +
// dim/bright bg), syntax highlighting for context lines, and line numbers.
// maxLines=0 means unlimited. width is the available rendering width (0 = no wrap/pad).
//
// Wrapping strategy: raw (uncolored) text is wrapped first, then each piece is
// independently colored. This avoids ANSI-code corruption that occurs when wrapping
// already-colored strings.
func renderDiffLines(lines []diffLine, maxLines, width int, oldTokens, newTokens [][]tokenizedChar) string {
	if len(lines) == 0 {
		return ""
	}
	maxNum := 0
	for _, dl := range lines {
		n := dl.newLine
		if dl.op == opDelete {
			n = dl.oldLine
		}
		if n > maxNum {
			maxNum = n
		}
	}
	numW := len(fmt.Sprintf("%d", maxNum))
	if numW < 1 {
		numW = 1
	}

	shown := len(lines)
	if maxLines > 0 && shown > maxLines {
		shown = maxLines
	}

	const indent = "     " // 5 spaces prepended to each line
	prefixW := numW + 4    // "N +  " or "N -  " visual width
	contentW := width - len(indent)
	textW := contentW - prefixW
	if textW < 1 {
		textW = 0
	}

	tokenLine := func(tl [][]tokenizedChar, idx int) []tokenizedChar {
		if idx > 0 && idx <= len(tl) {
			return tl[idx-1]
		}
		return nil
	}

	// padToWidth pads a rendered (ANSI-colored) string to targetW with bg color.
	padToWidth := func(s string, targetW int, bg lipgloss.Color) string {
		if targetW <= 0 {
			return s
		}
		pad := targetW - lipgloss.Width(s)
		if pad <= 0 {
			return s
		}
		return s + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", pad))
	}

	// wrapRaw splits raw (uncolored) text into pieces of at most w runes.
	wrapRaw := func(text string, w int) []string {
		if w <= 0 || text == "" {
			return []string{text}
		}
		return strings.Split(wrap.String(text, w), "\n")
	}

	// Pre-compute char-diff segments for paired delete/insert blocks.
	type intraEntry struct {
		segs []charDiffSegment
	}
	intraData := make(map[int]intraEntry, len(lines))
	for i := 0; i < len(lines); {
		if lines[i].op != opDelete {
			i++
			continue
		}
		delStart := i
		for i < len(lines) && lines[i].op == opDelete {
			i++
		}
		insStart := i
		for i < len(lines) && lines[i].op == opInsert {
			i++
		}
		numPairs := min(i-insStart, insStart-delStart)
		for k := 0; k < numPairs; k++ {
			segs := computeWordDiff(lines[delStart+k].text, lines[insStart+k].text)
			intraData[delStart+k] = intraEntry{segs}
			intraData[insStart+k] = intraEntry{segs}
		}
	}

	// writePieces writes wrapped pieces of a change line with correct per-piece coloring.
	// renderPiece(rawPiece, charOffset) produces the colored string for one piece.
	writePieces := func(sb *strings.Builder, firstPrefix string, bgBase lipgloss.Color, rawText string, renderPiece func(raw string, offset int) string) {
		pieces := wrapRaw(rawText, textW)
		contPrefix := lipgloss.NewStyle().Background(bgBase).Render(strings.Repeat(" ", prefixW))
		charOffset := 0
		for i, piece := range pieces {
			rendered := renderPiece(piece, charOffset)
			rendered = padToWidth(rendered, textW, bgBase)
			if i == 0 {
				sb.WriteString("\n" + indent + firstPrefix + rendered)
			} else {
				sb.WriteString("\n" + indent + contPrefix + rendered)
			}
			charOffset += len([]rune(piece))
		}
	}

	var sb strings.Builder
	for idx, dl := range lines[:shown] {
		n := dl.newLine
		if dl.op == opDelete {
			n = dl.oldLine
		}
		numStr := fmt.Sprintf("%*d", numW, n)

		switch dl.op {
		case opInsert:
			chars := tokenLine(newTokens, dl.newLine)
			entry, hasIntra := intraData[idx]
			writePieces(&sb, styleAddPrefix.Render(numStr+" +  "), bgAdd, dl.text, func(raw string, offset int) string {
				pieceLen := len([]rune(raw))
				if hasIntra {
					pieceSegs := segsForRange(entry.segs, offset, offset+pieceLen, charInsert)
					var pieceChars []tokenizedChar
					if chars != nil && offset < len(chars) {
						end := min(offset+pieceLen, len(chars))
						pieceChars = chars[offset:end]
					}
					return renderIntraLine(pieceSegs, pieceChars, bgAdd, bgInsBright, charInsert)
				}
				if chars != nil && offset < len(chars) {
					end := min(offset+pieceLen, len(chars))
					return renderCharsWithBg(chars[offset:end], bgAdd)
				}
				return lipgloss.NewStyle().Background(bgAdd).Render(raw)
			})

		case opDelete:
			chars := tokenLine(oldTokens, dl.oldLine)
			entry, hasIntra := intraData[idx]
			writePieces(&sb, styleDelPrefix.Render(numStr+" -  "), bgDel, dl.text, func(raw string, offset int) string {
				pieceLen := len([]rune(raw))
				if hasIntra {
					pieceSegs := segsForRange(entry.segs, offset, offset+pieceLen, charDelete)
					var pieceChars []tokenizedChar
					if chars != nil && offset < len(chars) {
						end := min(offset+pieceLen, len(chars))
						pieceChars = chars[offset:end]
					}
					return renderIntraLine(pieceSegs, pieceChars, bgDel, bgDelBright, charDelete)
				}
				if chars != nil && offset < len(chars) {
					end := min(offset+pieceLen, len(chars))
					return renderCharsWithBg(chars[offset:end], bgDel)
				}
				return lipgloss.NewStyle().Background(bgDel).Render(raw)
			})

		case opEqual:
			chars := tokenLine(newTokens, dl.newLine)
			pieces := wrapRaw(dl.text, textW)
			contPrefix := strings.Repeat(" ", prefixW)
			charOffset := 0
			for i, piece := range pieces {
				pieceLen := len([]rune(piece))
				var renderedPiece string
				if chars != nil && charOffset < len(chars) {
					end := min(charOffset+pieceLen, len(chars))
					renderedPiece = renderCharsWithBg(chars[charOffset:end], lipgloss.Color(""))
				} else {
					renderedPiece = piece
				}
				if i == 0 {
					sb.WriteString("\n" + indent + styleDim.Render(numStr+"  ") + "  " + renderedPiece)
				} else {
					sb.WriteString("\n" + indent + contPrefix + renderedPiece)
				}
				charOffset += pieceLen
			}
		}
	}
	remaining := len(lines) - shown
	if remaining > 0 {
		sb.WriteString("\n" + styleDim.Render(fmt.Sprintf("   … +%d lines (press o to expand)", remaining)))
	}
	return sb.String()
}

// ToolExpanded renders the tool call header plus ⎿-prefixed output lines.
// Long output lines are pre-wrapped with a hanging indent.
// If maxLines > 0, output is truncated after that many lines with a hint.
// Pass 0 for no limit.
func ToolExpanded(tc session.ToolCall, width int, rootDir string, maxLines int) string {
	header := ToolLine(tc, width, rootDir)
	if tc.Result == nil {
		return header
	}
	if (tc.Name == "Edit" || tc.Name == "Write") && !tc.Result.IsError {
		if diff, filePath, oldText, newText := buildEditDiff(tc); diff != nil {
			added, removed := diffStats(diff)
			ctx := diffWithContext(diff, 3)
			oldTokens := tokenizeCharsLines(filePath, oldText)
			newTokens := tokenizeCharsLines(filePath, newText)
			var sb strings.Builder
			sb.WriteString(header)
			sb.WriteString("\n  " + styleDim.Render("⎿") + "  " + diffSummaryStr(added, removed))
			sb.WriteString(renderDiffLines(ctx, 0, width, oldTokens, newTokens))
			return sb.String()
		}
	}
	content := ExpandTabs(strings.TrimRight(tc.Result.Content, "\n"))
	if content == "" {
		return header + "\n  " + styleDim.Render("⎿") + "  " + styleDim.Render("No output")
	}
	lines := strings.Split(content, "\n")
	truncated := 0
	if maxLines > 0 && len(lines) > maxLines {
		truncated = len(lines) - maxLines
		lines = lines[:maxLines]
	}
	var sb strings.Builder
	sb.WriteString(header)
	for i, line := range lines {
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
	if truncated > 0 {
		sb.WriteString("\n")
		sb.WriteString(styleDim.Render(fmt.Sprintf("   … +%d lines (press O to show all)", truncated)))
	}
	return sb.String()
}
