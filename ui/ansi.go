package ui

import "unicode/utf8"

// walkCSI iterates over a string containing ANSI CSI sequences, calling onCSI
// for each CSI sequence (the full "\x1b[...X" slice) and onRune for each
// visible rune. This eliminates the duplicated CSI-walk pattern used across
// ansiStrip, insertCursorAt, highlightSearchInLine, etc.
func walkCSI(s string, onCSI func(seq string), onRune func(r rune)) {
	i := 0
	for i < len(s) {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) {
				j++ // include the final byte
			}
			if onCSI != nil {
				onCSI(s[i:j])
			}
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if onRune != nil {
			onRune(r)
		}
		i += size
	}
}

// walkCSIWithOffset is like walkCSI but also provides the byte offset of each
// CSI sequence or rune in the original string. This is needed by
// highlightSearchInLine which maps visible runes back to byte positions.
func walkCSIWithOffset(s string, onCSI func(seq string, offset int), onRune func(r rune, offset int)) {
	i := 0
	for i < len(s) {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) {
				j++
			}
			if onCSI != nil {
				onCSI(s[i:j], i)
			}
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if onRune != nil {
			onRune(r, i)
		}
		i += size
	}
}
