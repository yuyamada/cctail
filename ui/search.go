package ui

import (
	"strings"
	"unicode"
)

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
// isCurrent selects orange (current match) vs yellow (all other matches).
// Uses the same trackBg mechanism as insertCursorAt to restore pre-existing
// background colors after each match span ends.
func highlightSearchInLine(line, query string, isCurrent bool) string {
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

	hlColor := "\x1b[43m" // yellow
	if isCurrent {
		hlColor = "\x1b[48;5;214m" // orange
	}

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
			out.WriteString(hlColor)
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

// computeSearchMatches rebuilds searchMatches from m.content using m.searchQuery
// (case-insensitive, one entry per matching line). Sets searchIdx to 0 if matches
// exist, -1 otherwise.
func (m *Model) computeSearchMatches() {
	m.searchMatches = nil
	m.searchIdx = -1
	if m.searchQuery == "" {
		return
	}
	q := strings.ToLower(m.searchQuery)
	for i, line := range strings.Split(m.content, "\n") {
		if strings.Contains(strings.ToLower(ansiStrip(line)), q) {
			m.searchMatches = append(m.searchMatches, i)
		}
	}
	if len(m.searchMatches) > 0 {
		m.searchIdx = 0
	}
}

// scrollToCurrentMatch scrolls the viewport to bring the current match line into
// view using minimum scroll: if already visible, nothing changes; otherwise snaps
// to top of viewport.
func (m *Model) scrollToCurrentMatch() {
	if m.searchIdx < 0 || m.searchIdx >= len(m.searchMatches) {
		return
	}
	line := m.searchMatches[m.searchIdx]
	if line < m.viewport.YOffset || line >= m.viewport.YOffset+m.viewport.Height {
		m.viewport.SetYOffset(line)
	}
}

// nextMatch advances to the next search match (wrapping), scrolls, and refreshes.
func (m *Model) nextMatch() {
	if len(m.searchMatches) == 0 {
		return
	}
	m.searchIdx = (m.searchIdx + 1) % len(m.searchMatches)
	m.scrollToCurrentMatch()
	m.setViewportContent()
}

// prevMatch moves to the previous search match (wrapping), scrolls, and refreshes.
func (m *Model) prevMatch() {
	if len(m.searchMatches) == 0 {
		return
	}
	m.searchIdx = (m.searchIdx - 1 + len(m.searchMatches)) % len(m.searchMatches)
	m.scrollToCurrentMatch()
	m.setViewportContent()
}
