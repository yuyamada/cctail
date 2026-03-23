package ui

import (
	"encoding/json"
	"testing"

	"github.com/yuyamada/cctail/session"
)

func TestFocusedBlockText_TextBlock(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	msg := session.Message{
		UUID:   "abc",
		Role:   session.RoleAssistant,
		Blocks: []session.Block{session.TextBlock{Text: "hello world"}},
	}
	m.AddMessage(msg)
	m.focusedID = "abc-0"

	got := m.focusedBlockText()
	if got != "hello world" {
		t.Errorf("focusedBlockText() = %q, want %q", got, "hello world")
	}
}

func TestFocusedBlockText_ToolCallResult(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	tc := session.ToolCall{
		ID:    "tool1",
		Name:  "Read",
		Input: json.RawMessage(`{"file_path":"foo.go"}`),
		Result: &session.ToolResult{
			Content: "package main",
			IsError: false,
		},
	}
	msg := session.Message{
		UUID:   "abc",
		Role:   session.RoleAssistant,
		Blocks: []session.Block{tc},
	}
	m.AddMessage(msg)
	m.focusedID = "tool1"

	got := m.focusedBlockText()
	if got != "package main" {
		t.Errorf("focusedBlockText() = %q, want %q", got, "package main")
	}
}

func TestFocusedBlockText_ToolCallInflight(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	input := json.RawMessage(`{"file_path":"bar.go"}`)
	tc := session.ToolCall{
		ID:     "tool2",
		Name:   "Read",
		Input:  input,
		Result: nil,
	}
	msg := session.Message{
		UUID:   "abc",
		Role:   session.RoleAssistant,
		Blocks: []session.Block{tc},
	}
	m.AddMessage(msg)
	m.focusedID = "tool2"

	got := m.focusedBlockText()
	if got != string(input) {
		t.Errorf("focusedBlockText() = %q, want %q", got, string(input))
	}
}

func TestFocusedBlockText_NoFocus(t *testing.T) {
	m := NewModel(Config{Width: 80, Height: 24})
	if got := m.focusedBlockText(); got != "" {
		t.Errorf("focusedBlockText() with no focus = %q, want %q", got, "")
	}
}
