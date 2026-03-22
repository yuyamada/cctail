package render

import (
	"strings"
	"unicode"
)

type charDiffOp int

const (
	charEqual  charDiffOp = iota
	charInsert            // present in new, not in old
	charDelete            // present in old, not in new
)

type charDiffSegment struct {
	op   charDiffOp
	text string
}

// computeCharDiff performs an LCS-based character-level diff between two strings.
// Consecutive same-op runes are merged into segments.
func computeCharDiff(oldStr, newStr string) []charDiffSegment {
	old := []rune(oldStr)
	nw := []rune(newStr)
	m, n := len(old), len(nw)

	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if old[i-1] == nw[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else if dp[i-1][j] >= dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}

	raw := make([]charDiffSegment, 0, m+n)
	i, j := m, n
	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && old[i-1] == nw[j-1]:
			raw = append(raw, charDiffSegment{op: charEqual, text: string(old[i-1])})
			i--
			j--
		case j > 0 && (i == 0 || dp[i][j-1] >= dp[i-1][j]):
			raw = append(raw, charDiffSegment{op: charInsert, text: string(nw[j-1])})
			j--
		default:
			raw = append(raw, charDiffSegment{op: charDelete, text: string(old[i-1])})
			i--
		}
	}

	// Reverse
	for l, r := 0, len(raw)-1; l < r; l, r = l+1, r-1 {
		raw[l], raw[r] = raw[r], raw[l]
	}

	// Merge consecutive same-op segments
	merged := make([]charDiffSegment, 0, len(raw))
	for _, seg := range raw {
		if len(merged) > 0 && merged[len(merged)-1].op == seg.op {
			merged[len(merged)-1].text += seg.text
		} else {
			merged = append(merged, seg)
		}
	}
	return merged
}

type diffOp int

const (
	opEqual  diffOp = iota
	opInsert
	opDelete
)

type diffLine struct {
	op      diffOp
	text    string
	oldLine int // 1-based; 0 for pure insertions
	newLine int // 1-based; 0 for pure deletions
}

// computeLineDiff performs an LCS-based line-level diff between oldText and newText.
func computeLineDiff(oldText, newText string) []diffLine {
	oldLines := splitLines(oldText)
	newLines := splitLines(newText)

	m, n := len(oldLines), len(newLines)

	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if oldLines[i-1] == newLines[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else if dp[i-1][j] >= dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}

	result := make([]diffLine, 0, m+n)
	i, j := m, n
	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && oldLines[i-1] == newLines[j-1]:
			result = append(result, diffLine{op: opEqual, text: oldLines[i-1], oldLine: i, newLine: j})
			i--
			j--
		case j > 0 && (i == 0 || dp[i][j-1] >= dp[i-1][j]):
			result = append(result, diffLine{op: opInsert, text: newLines[j-1], newLine: j})
			j--
		default:
			result = append(result, diffLine{op: opDelete, text: oldLines[i-1], oldLine: i})
			i--
		}
	}

	for l, r := 0, len(result)-1; l < r; l, r = l+1, r-1 {
		result[l], result[r] = result[r], result[l]
	}
	return result
}

// diffStats counts added and removed lines.
func diffStats(lines []diffLine) (added, removed int) {
	for _, dl := range lines {
		switch dl.op {
		case opInsert:
			added++
		case opDelete:
			removed++
		}
	}
	return
}

// diffWithContext returns only the lines near changes, with contextN equal lines on each side.
func diffWithContext(lines []diffLine, contextN int) []diffLine {
	n := len(lines)
	if n == 0 {
		return nil
	}
	include := make([]bool, n)
	for i, dl := range lines {
		if dl.op == opEqual {
			continue
		}
		start := i - contextN
		if start < 0 {
			start = 0
		}
		end := i + contextN
		if end >= n {
			end = n - 1
		}
		for k := start; k <= end; k++ {
			include[k] = true
		}
	}
	out := make([]diffLine, 0, n)
	for i, dl := range lines {
		if include[i] {
			out = append(out, dl)
		}
	}
	return out
}

// segsForRange returns the subset of charDiffSegments that fall within the
// character range [start, end) on the given side (charEqual + side chars only).
// Returned segments have texts clipped to the range; their lengths sum to end-start.
func segsForRange(segs []charDiffSegment, start, end int, side charDiffOp) []charDiffSegment {
	var result []charDiffSegment
	pos := 0
	for _, seg := range segs {
		if seg.op != charEqual && seg.op != side {
			continue
		}
		runes := []rune(seg.text)
		segEnd := pos + len(runes)
		if segEnd <= start {
			pos = segEnd
			continue
		}
		if pos >= end {
			break
		}
		clipStart := start - pos
		if clipStart < 0 {
			clipStart = 0
		}
		clipEnd := end - pos
		if clipEnd > len(runes) {
			clipEnd = len(runes)
		}
		result = append(result, charDiffSegment{op: seg.op, text: string(runes[clipStart:clipEnd])})
		pos = segEnd
	}
	return result
}

// isWordRune reports whether r is a word character (letter, digit, or underscore).
func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// tokenizeWords splits s into tokens: consecutive word runes form one token,
// consecutive non-word runes form another. This preserves all content.
func tokenizeWords(s string) []string {
	if s == "" {
		return nil
	}
	var tokens []string
	runes := []rune(s)
	i := 0
	for i < len(runes) {
		isWord := isWordRune(runes[i])
		j := i + 1
		for j < len(runes) && isWordRune(runes[j]) == isWord {
			j++
		}
		tokens = append(tokens, string(runes[i:j]))
		i = j
	}
	return tokens
}

// computeWordDiff performs an LCS-based word-level diff between two strings.
// Words are runs of letter/digit/underscore; all other runs are separate tokens.
func computeWordDiff(oldStr, newStr string) []charDiffSegment {
	oldToks := tokenizeWords(oldStr)
	newToks := tokenizeWords(newStr)
	m, n := len(oldToks), len(newToks)

	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if oldToks[i-1] == newToks[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else if dp[i-1][j] >= dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}

	raw := make([]charDiffSegment, 0, m+n)
	i, j := m, n
	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && oldToks[i-1] == newToks[j-1]:
			raw = append(raw, charDiffSegment{op: charEqual, text: oldToks[i-1]})
			i--
			j--
		case j > 0 && (i == 0 || dp[i][j-1] >= dp[i-1][j]):
			raw = append(raw, charDiffSegment{op: charInsert, text: newToks[j-1]})
			j--
		default:
			raw = append(raw, charDiffSegment{op: charDelete, text: oldToks[i-1]})
			i--
		}
	}

	for l, r := 0, len(raw)-1; l < r; l, r = l+1, r-1 {
		raw[l], raw[r] = raw[r], raw[l]
	}

	// Merge consecutive same-op segments
	merged := make([]charDiffSegment, 0, len(raw))
	for _, seg := range raw {
		if len(merged) > 0 && merged[len(merged)-1].op == seg.op {
			merged[len(merged)-1].text += seg.text
		} else {
			merged = append(merged, seg)
		}
	}
	return merged
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
