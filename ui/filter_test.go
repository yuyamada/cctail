package ui

import (
	"testing"

	"github.com/yuyamada/cctail/session"
)

func TestFilterLabel(t *testing.T) {
	tests := []struct {
		mode FilterMode
		want string
	}{
		{FilterAll, ""},
		{FilterUser, "user"},
		{FilterAssistant, "assistant"},
		{FilterTools, "tools"},
	}
	for _, tt := range tests {
		if got := tt.mode.FilterLabel(); got != tt.want {
			t.Errorf("FilterMode(%d).FilterLabel() = %q, want %q", tt.mode, got, tt.want)
		}
	}
}

func TestShouldRenderBlock_FilterAll(t *testing.T) {
	msg := session.Message{Role: session.RoleUser}
	if !shouldRenderBlock(FilterAll, msg, session.TextBlock{Text: "hi"}) {
		t.Error("FilterAll should pass TextBlock")
	}
	if !shouldRenderBlock(FilterAll, msg, session.ToolCall{ID: "1", Name: "Read"}) {
		t.Error("FilterAll should pass ToolCall")
	}
}

func TestShouldRenderBlock_FilterUser(t *testing.T) {
	userMsg := session.Message{Role: session.RoleUser}
	assistMsg := session.Message{Role: session.RoleAssistant}

	if !shouldRenderBlock(FilterUser, userMsg, session.TextBlock{Text: "hi"}) {
		t.Error("FilterUser should pass user TextBlock")
	}
	if shouldRenderBlock(FilterUser, assistMsg, session.TextBlock{Text: "hi"}) {
		t.Error("FilterUser should skip assistant TextBlock")
	}
	if shouldRenderBlock(FilterUser, assistMsg, session.ToolCall{ID: "1"}) {
		t.Error("FilterUser should skip ToolCall")
	}
}

func TestShouldRenderBlock_FilterTools(t *testing.T) {
	msg := session.Message{Role: session.RoleAssistant}

	if !shouldRenderBlock(FilterTools, msg, session.ToolCall{ID: "1", Name: "Read"}) {
		t.Error("FilterTools should pass ToolCall")
	}
	if shouldRenderBlock(FilterTools, msg, session.TextBlock{Text: "hi"}) {
		t.Error("FilterTools should skip TextBlock")
	}
}

func TestShouldRenderBlock_FilterErrors(t *testing.T) {
	msg := session.Message{Role: session.RoleAssistant}

	errorCall := session.ToolCall{ID: "1", Name: "Bash", Result: &session.ToolResult{Content: "not found", IsError: true}}
	okCall := session.ToolCall{ID: "2", Name: "Read", Result: &session.ToolResult{Content: "ok", IsError: false}}
	inflightCall := session.ToolCall{ID: "3", Name: "Edit", Result: nil}

	if !shouldRenderBlock(FilterErrors, msg, errorCall) {
		t.Error("FilterErrors should pass error ToolCall")
	}
	if shouldRenderBlock(FilterErrors, msg, okCall) {
		t.Error("FilterErrors should skip non-error ToolCall")
	}
	if shouldRenderBlock(FilterErrors, msg, inflightCall) {
		t.Error("FilterErrors should skip in-flight ToolCall")
	}
	if shouldRenderBlock(FilterErrors, msg, session.TextBlock{Text: "hi"}) {
		t.Error("FilterErrors should skip TextBlock")
	}
}

func TestFilterLabel_Errors(t *testing.T) {
	if got := FilterErrors.FilterLabel(); got != "errors" {
		t.Errorf("FilterErrors.FilterLabel() = %q, want %q", got, "errors")
	}
}
