package ui

import (
	"sort"
	"strings"
	"unicode"

	"github.com/yuyamada/cctail/session"
)

// searchMatch identifies a single occurrence of the search query in the content.
type searchMatch struct {
	line int // line index into content
	col  int // visible rune index of match start within the line (-1 for collapsed tool matches)
}

// ansiStrip removes all CSI escape sequences from s, returning only visible text.
func ansiStrip(s string) string {
	var out strings.Builder
	walkCSI(s, nil, func(r rune) {
		out.WriteRune(r)
	})
	return out.String()
}

// highlightSearchInLine injects ANSI highlight codes around all case-insensitive
// occurrences of query in line, which may contain ANSI escape sequences.
// currentCol is the visible rune index of the focused match on this line, or -1
// if none. The focused match gets orange; all others get dark gray.
// Uses the same trackBg mechanism as insertCursorAt to restore pre-existing
// background colors after each match span ends.
func highlightSearchInLine(line, query string, currentCol int) string {
	if query == "" {
		return line
	}

	// Collect visible runes and their byte offsets in the original string.
	type visChar struct {
		r      rune
		offset int
	}
	var vis []visChar
	walkCSIWithOffset(line, nil, func(r rune, offset int) {
		vis = append(vis, visChar{r: r, offset: offset})
	})
	if len(vis) == 0 {
		return line
	}

	// Build lowercase rune slice for matching.
	qRunes := []rune(strings.ToLower(query))
	visLower := make([]rune, len(vis))
	for idx, vc := range vis {
		visLower[idx] = unicode.ToLower(vc.r)
	}

	// Find all match spans (rune indices into vis).
	type span struct{ start, end int }
	var spans []span
	for idx := 0; idx <= len(vis)-len(qRunes); {
		match := true
		for j := 0; j < len(qRunes); j++ {
			if visLower[idx+j] != qRunes[j] {
				match = false
				break
			}
		}
		if match {
			spans = append(spans, span{idx, idx + len(qRunes)})
			idx += len(qRunes)
		} else {
			idx++
		}
	}
	if len(spans) == 0 {
		return line
	}

	const (
		hlDefault = "\x1b[48;5;239m"  // dark gray (non-focused matches)
		hlCurrent = "\x1b[48;5;214m"  // orange (focused match)
	)

	// Replay original string, injecting highlight codes at match boundaries.
	// bgAtMatchStart captures the bg value at the moment a span opens, so that
	// after the span closes we restore the background that was active *before*
	// the match — not whatever activeBg has become from CSI inside the match.
	var out strings.Builder
	activeBg := "\x1b[49m"
	bgAtMatchStart := "\x1b[49m"
	visIdx := 0
	spanIdx := 0

	walkCSI(line, func(seq string) {
		if len(seq) > 0 && seq[len(seq)-1] == 'm' {
			activeBg = trackBg(activeBg, seq, seq[2:len(seq)-1])
		}
		out.WriteString(seq)
	}, func(r rune) {
		// Inject start-of-highlight before this rune; snapshot bg at entry.
		if spanIdx < len(spans) && visIdx == spans[spanIdx].start {
			bgAtMatchStart = activeBg
			if spans[spanIdx].start == currentCol {
				out.WriteString(hlCurrent)
			} else {
				out.WriteString(hlDefault)
			}
		}

		out.WriteRune(r)
		visIdx++

		// Inject end-of-highlight after this rune; restore pre-match bg.
		if spanIdx < len(spans) && visIdx == spans[spanIdx].end {
			out.WriteString("\x1b[49m")
			out.WriteString(bgAtMatchStart)
			spanIdx++
		}
	})

	return out.String()
}

// parseSearchPrefix splits a search query into an optional prefix filter and
// the remaining query text. Supported prefixes: "tool:", "error:".
func parseSearchPrefix(query string) (prefix, remainder string) {
	for _, p := range []string{"tool:", "error:"} {
		if strings.HasPrefix(strings.ToLower(query), p) {
			return p, query[len(p):]
		}
	}
	return "", query
}

// computeSearchMatches rebuilds searchMatches from m.content using m.searchQuery
// (case-insensitive, one entry per occurrence). Sets searchIdx to 0 if matches
// exist, -1 otherwise.
//
// Prefix filters narrow matches by block type:
//   - "tool:<name>" — only tool call blocks whose name contains <name>
//   - "error:<text>" — only tool call blocks with error results containing <text>
//   - no prefix — search all visible text (original behavior)
func (m *Model) computeSearchMatches() {
	m.searchMatches = nil
	m.searchIdx = -1
	if m.searchQuery == "" {
		return
	}

	prefix, remainder := parseSearchPrefix(m.searchQuery)

	if prefix == "" {
		// Default: search all visible text (rendered content).
		q := strings.ToLower(m.searchQuery)
		qLen := len([]rune(q))
		seenLines := make(map[int]bool)
		for i, line := range strings.Split(m.content, "\n") {
			stripped := strings.ToLower(ansiStrip(line))
			runes := []rune(stripped)
			for pos := 0; pos <= len(runes)-qLen; {
				if string(runes[pos:pos+qLen]) == q {
					m.searchMatches = append(m.searchMatches, searchMatch{line: i, col: pos})
					seenLines[i] = true
					pos += qLen
				} else {
					pos++
				}
			}
		}
		// Also search collapsed ToolCall content (not present in m.content).
		for _, msg := range m.messages {
			for _, block := range msg.Blocks {
				tc, ok := block.(session.ToolCall)
				if !ok || m.expandedTools[tc.ID] {
					continue
				}
				text := strings.ToLower(tc.Name) + " " + strings.ToLower(string(tc.Input))
				if tc.Result != nil {
					text += " " + strings.ToLower(tc.Result.Content)
				}
				if !strings.Contains(text, q) {
					continue
				}
				// Find the first lineMap entry for this block (collapsed header).
				for i, id := range m.lineMap {
					if id == tc.ID && !seenLines[i] {
						m.searchMatches = append(m.searchMatches, searchMatch{line: i, col: -1})
						seenLines[i] = true
						break
					}
				}
			}
		}
		// Sort by (line, col) descending — newest (bottom) first.
		sort.Slice(m.searchMatches, func(i, j int) bool {
			if m.searchMatches[i].line != m.searchMatches[j].line {
				return m.searchMatches[i].line > m.searchMatches[j].line
			}
			return m.searchMatches[i].col > m.searchMatches[j].col
		})
	} else {
		// Build block ID → ToolCall index for prefix-filtered search.
		toolByID := m.buildToolIndex()
		matchingIDs := make(map[string]bool)
		q := strings.ToLower(remainder)

		for id, tc := range toolByID {
			switch prefix {
			case "tool:":
				if q == "" || strings.Contains(strings.ToLower(tc.Name), q) {
					matchingIDs[id] = true
				}
			case "error:":
				if tc.Result != nil && tc.Result.IsError {
					if q == "" || strings.Contains(strings.ToLower(tc.Result.Content), q) {
						matchingIDs[id] = true
					}
				}
			}
		}

		// Map matching block IDs to content line indices via lineMap.
		for i, id := range m.lineMap {
			if matchingIDs[id] {
				m.searchMatches = append(m.searchMatches, searchMatch{line: i, col: -1})
			}
		}
	}

	if len(m.searchMatches) > 0 {
		m.searchIdx = 0
	}
}

// buildToolIndex builds a map from tool call block ID to ToolCall for
// prefix-filtered search.
func (m *Model) buildToolIndex() map[string]session.ToolCall {
	idx := make(map[string]session.ToolCall)
	for _, msg := range m.messages {
		for _, b := range msg.Blocks {
			if tc, ok := b.(session.ToolCall); ok {
				idx[tc.ID] = tc
			}
		}
	}
	return idx
}

// scrollToCurrentMatch scrolls the viewport to bring the current match line into
// view using minimum scroll: if already visible, nothing changes; otherwise snaps
// to top of viewport.
func (m *Model) scrollToCurrentMatch() {
	if m.searchIdx < 0 || m.searchIdx >= len(m.searchMatches) {
		return
	}
	line := m.searchMatches[m.searchIdx].line
	if line < m.viewport.YOffset || line >= m.viewport.YOffset+m.viewport.Height {
		m.viewport.SetYOffset(line)
	}
}

// expandMatchIfCollapsed checks whether the current search match is inside a
// collapsed ToolCall block; if so, it expands the block, re-renders the
// viewport, re-computes search matches, and re-positions searchIdx to the
// same block so the highlighted content becomes visible.
func (m *Model) expandMatchIfCollapsed() {
	if m.searchIdx < 0 || m.searchIdx >= len(m.searchMatches) {
		return
	}
	line := m.searchMatches[m.searchIdx].line
	if line < 0 || line >= len(m.lineMap) {
		return
	}
	blockID := m.lineMap[line]
	if blockID == "" || m.expandedTools[blockID] {
		return
	}
	// Confirm the block is a ToolCall before expanding.
	for _, msg := range m.messages {
		for _, b := range msg.Blocks {
			if tc, ok := b.(session.ToolCall); ok && tc.ID == blockID {
				m.expandedTools[blockID] = true
				m.toolRenderCache = make(map[string]string)
				m.refreshViewport()
				m.computeSearchMatches()
				// Re-find searchIdx: first match whose block is this ID.
				for i, sm := range m.searchMatches {
					if sm.line < len(m.lineMap) && m.lineMap[sm.line] == blockID {
						m.searchIdx = i
						return
					}
				}
				return
			}
		}
	}
}

// syncFocusToSearchMatch moves focusedID and cursorLine to the block and line
// of the current search match so that subsequent cursor movement (j/k) starts
// from the match position rather than the pre-search location.
func (m *Model) syncFocusToSearchMatch() {
	if m.searchIdx < 0 || m.searchIdx >= len(m.searchMatches) {
		return
	}
	line := m.searchMatches[m.searchIdx].line
	if line < 0 || line >= len(m.lineMap) {
		return
	}
	blockID := m.lineMap[line]
	if blockID != "" {
		m.focusedID = blockID
	}
	m.cursorLine = line
	m.cursorCol = 1
	m.refreshViewport()
}

// nextMatch advances to the next search match (wrapping), expands collapsed
// blocks if needed, syncs focus, scrolls, and refreshes.
func (m *Model) nextMatch() {
	if len(m.searchMatches) == 0 {
		return
	}
	m.searchIdx = (m.searchIdx + 1) % len(m.searchMatches)
	m.expandMatchIfCollapsed()
	m.syncFocusToSearchMatch()
	m.scrollToCurrentMatch()
	m.setViewportContent()
}

// prevMatch moves to the previous search match (wrapping), expands collapsed
// blocks if needed, syncs focus, scrolls, and refreshes.
func (m *Model) prevMatch() {
	if len(m.searchMatches) == 0 {
		return
	}
	m.searchIdx = (m.searchIdx - 1 + len(m.searchMatches)) % len(m.searchMatches)
	m.expandMatchIfCollapsed()
	m.syncFocusToSearchMatch()
	m.scrollToCurrentMatch()
	m.setViewportContent()
}
