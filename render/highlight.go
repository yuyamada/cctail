package render

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/lipgloss"
)

var syntaxStyle = styles.Get("monokai")

var (
	bgAdd = lipgloss.Color("#1c3a20")
	bgDel = lipgloss.Color("#3a1c1c")

	bgDelBright = lipgloss.Color("#5c2020")
	bgInsBright = lipgloss.Color("#205c20")
)

// tokenizedChar holds a single rune with its syntax-derived style.
type tokenizedChar struct {
	r    rune
	fg   lipgloss.Color
	bold bool
}

// highlightCodeLines tokenizes code using the named language (e.g. "go", "python")
// and returns a per-line slice of tokenizedChar ready for renderCharsWithBg.
// Falls back to plain text if the language is unrecognised.
func highlightCodeLines(lang, code string) [][]tokenizedChar {
	if code == "" {
		return nil
	}
	lexer := lexers.Get(lang)
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lexer = chroma.Coalesce(lexer)

	it, err := lexer.Tokenise(nil, code)
	if err != nil {
		rawLines := strings.Split(code, "\n")
		result := make([][]tokenizedChar, len(rawLines))
		for i, l := range rawLines {
			for _, r := range l {
				result[i] = append(result[i], tokenizedChar{r: r})
			}
		}
		return result
	}

	var lines [][]tokenizedChar
	var current []tokenizedChar
	for token := it(); token != chroma.EOF; token = it() {
		entry := syntaxStyle.Get(token.Type)
		var fg lipgloss.Color
		if entry.Colour.IsSet() {
			fg = lipgloss.Color(entry.Colour.String())
		}
		bold := entry.Bold == chroma.Yes
		for _, r := range token.Value {
			if r == '\n' {
				lines = append(lines, current)
				current = nil
			} else {
				current = append(current, tokenizedChar{r: r, fg: fg, bold: bold})
			}
		}
	}
	return append(lines, current)
}

// tokenizeCharsLines tokenizes text using the lexer for filename and returns
// a per-line slice of tokenizedChar (newlines are used as line separators only).
func tokenizeCharsLines(filename, text string) [][]tokenizedChar {
	if text == "" {
		return nil
	}
	lexer := lexers.Match(filename)
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lexer = chroma.Coalesce(lexer)

	it, err := lexer.Tokenise(nil, text)
	if err != nil {
		// Fallback: no colors
		rawLines := strings.Split(text, "\n")
		result := make([][]tokenizedChar, len(rawLines))
		for i, l := range rawLines {
			for _, r := range l {
				result[i] = append(result[i], tokenizedChar{r: r})
			}
		}
		return result
	}

	var lines [][]tokenizedChar
	var current []tokenizedChar
	for token := it(); token != chroma.EOF; token = it() {
		entry := syntaxStyle.Get(token.Type)
		var fg lipgloss.Color
		if entry.Colour.IsSet() {
			fg = lipgloss.Color(entry.Colour.String())
		}
		bold := entry.Bold == chroma.Yes
		for _, r := range token.Value {
			if r == '\n' {
				lines = append(lines, current)
				current = nil
			} else {
				current = append(current, tokenizedChar{r: r, fg: fg, bold: bold})
			}
		}
	}
	lines = append(lines, current)
	return lines
}

// renderCharsPlain renders tokenized chars with only foreground colors (no background).
func renderCharsPlain(chars []tokenizedChar) string {
	type run struct {
		text string
		fg   lipgloss.Color
		bold bool
	}
	var runs []run
	for _, c := range chars {
		if len(runs) > 0 && runs[len(runs)-1].fg == c.fg && runs[len(runs)-1].bold == c.bold {
			runs[len(runs)-1].text += string(c.r)
		} else {
			runs = append(runs, run{text: string(c.r), fg: c.fg, bold: c.bold})
		}
	}
	var sb strings.Builder
	for _, r := range runs {
		s := lipgloss.NewStyle()
		if r.fg != "" {
			s = s.Foreground(r.fg)
		}
		if r.bold {
			s = s.Bold(true)
		}
		sb.WriteString(s.Render(r.text))
	}
	return sb.String()
}

// renderCharsWithBg renders tokenized chars with a uniform background color,
// grouping consecutive chars with the same style into a single Render call.
func renderCharsWithBg(chars []tokenizedChar, bg lipgloss.Color) string {
	type run struct {
		text string
		fg   lipgloss.Color
		bold bool
	}
	var runs []run
	for _, c := range chars {
		if len(runs) > 0 && runs[len(runs)-1].fg == c.fg && runs[len(runs)-1].bold == c.bold {
			runs[len(runs)-1].text += string(c.r)
		} else {
			runs = append(runs, run{text: string(c.r), fg: c.fg, bold: c.bold})
		}
	}
	var sb strings.Builder
	for _, r := range runs {
		s := lipgloss.NewStyle().Background(bg)
		if r.fg != "" {
			s = s.Foreground(r.fg)
		}
		if r.bold {
			s = s.Bold(true)
		}
		sb.WriteString(s.Render(r.text))
	}
	return sb.String()
}

// renderIntraLineDel renders a deleted line using character-level diff segments
// and per-character syntax colors. Unchanged chars use dim bg, deleted chars use
// bright bg. fg comes from syntax highlighting.
func renderIntraLineDel(segs []charDiffSegment, oldChars []tokenizedChar) string {
	return renderIntraLine(segs, oldChars, bgDel, bgDelBright, charDelete)
}

// renderIntraLineIns renders an inserted line using character-level diff segments
// and per-character syntax colors. Unchanged chars use dim bg, inserted chars use
// bright bg. fg comes from syntax highlighting.
func renderIntraLineIns(segs []charDiffSegment, newChars []tokenizedChar) string {
	return renderIntraLine(segs, newChars, bgAdd, bgInsBright, charInsert)
}

// renderIntraLine is the shared implementation for intra-line diff rendering.
// changedOp is the op that gets bgBright; the opposite op's segments are skipped.
func renderIntraLine(segs []charDiffSegment, chars []tokenizedChar, bgDim, bgBright lipgloss.Color, changedOp charDiffOp) string {
	type styledRun struct {
		text string
		fg   lipgloss.Color
		bg   lipgloss.Color
		bold bool
	}
	var runs []styledRun
	pos := 0
	for _, seg := range segs {
		// Skip segments from the "other" side (e.g. skip charInsert when rendering del)
		if seg.op != charEqual && seg.op != changedOp {
			continue
		}
		var bg lipgloss.Color
		if seg.op == changedOp {
			bg = bgBright
		} else {
			bg = bgDim
		}
		for _, r := range []rune(seg.text) {
			var fg lipgloss.Color
			bold := false
			if pos < len(chars) {
				fg = chars[pos].fg
				bold = chars[pos].bold
			}
			if len(runs) > 0 && runs[len(runs)-1].fg == fg && runs[len(runs)-1].bg == bg && runs[len(runs)-1].bold == bold {
				runs[len(runs)-1].text += string(r)
			} else {
				runs = append(runs, styledRun{text: string(r), fg: fg, bg: bg, bold: bold})
			}
			pos++
		}
	}
	var sb strings.Builder
	for _, r := range runs {
		s := lipgloss.NewStyle().Background(r.bg)
		if r.fg != "" {
			s = s.Foreground(r.fg)
		}
		if r.bold {
			s = s.Bold(true)
		}
		sb.WriteString(s.Render(r.text))
	}
	return sb.String()
}
