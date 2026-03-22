package ui

import (
	"strings"
	"testing"
)

func TestAnsiStrip(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"plain", "hello world", "hello world"},
		{"color code", "\x1b[32mhello\x1b[0m", "hello"},
		{"256 color bg", "\x1b[48;5;214mfoo\x1b[49m", "foo"},
		{"nested sequences", "\x1b[1m\x1b[32mbold green\x1b[0m", "bold green"},
		{"empty", "", ""},
		{"only escape", "\x1b[0m", ""},
		{"multibyte rune", "\x1b[32m日本語\x1b[0m", "日本語"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ansiStrip(tt.input)
			if got != tt.want {
				t.Errorf("ansiStrip(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestHighlightSearchInLine(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		query     string
		isCurrent bool
		wantCode  string
		wantMatch bool
	}{
		{
			name:      "plain match yellow",
			line:      "hello world",
			query:     "hello",
			isCurrent: false,
			wantCode:  "\x1b[43m",
			wantMatch: true,
		},
		{
			name:      "current match orange",
			line:      "hello world",
			query:     "hello",
			isCurrent: true,
			wantCode:  "\x1b[48;5;214m",
			wantMatch: true,
		},
		{
			name:      "no match unchanged",
			line:      "hello world",
			query:     "xyz",
			isCurrent: false,
			wantCode:  "\x1b[43m",
			wantMatch: false,
		},
		{
			name:      "case insensitive",
			line:      "Hello World",
			query:     "hello",
			isCurrent: false,
			wantCode:  "\x1b[43m",
			wantMatch: true,
		},
		{
			name:      "match within ansi",
			line:      "\x1b[32mhello\x1b[0m world",
			query:     "hello",
			isCurrent: false,
			wantCode:  "\x1b[43m",
			wantMatch: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := highlightSearchInLine(tt.line, tt.query, tt.isCurrent)
			has := strings.Contains(got, tt.wantCode)
			if has != tt.wantMatch {
				t.Errorf("highlightSearchInLine(%q, %q, %v): contains %q = %v, want %v\ngot: %q",
					tt.line, tt.query, tt.isCurrent, tt.wantCode, has, tt.wantMatch, got)
			}
			if tt.wantMatch {
				if !strings.Contains(strings.ToLower(ansiStrip(got)), strings.ToLower(tt.query)) {
					t.Errorf("stripped output should still contain query %q, got stripped: %q", tt.query, ansiStrip(got))
				}
			}
		})
	}
}

func TestHighlightSearchInLineMultipleMatches(t *testing.T) {
	line := "foo bar foo baz foo"
	got := highlightSearchInLine(line, "foo", false)
	count := strings.Count(got, "\x1b[43m")
	if count != 3 {
		t.Errorf("expected 3 highlight starts for 3 occurrences of 'foo', got %d\nline: %q", count, got)
	}
}

func TestHighlightSearchInLineBgRestored(t *testing.T) {
	line := "\x1b[48;5;52mred bg hello world\x1b[49m"
	got := highlightSearchInLine(line, "hello", false)
	if !strings.Contains(got, "\x1b[48;5;52m") {
		t.Errorf("bg color should be restored after match end\ngot: %q", got)
	}
}
