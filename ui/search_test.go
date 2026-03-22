package ui

import "testing"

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
