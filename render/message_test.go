package render_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuyamada/cctail/render"
	"github.com/yuyamada/cctail/session"
)

func TestUserText_SingleLine(t *testing.T) {
	out := render.UserText("hello world", 0)
	if !strings.Contains(out, "❯ hello world") {
		t.Errorf("got %q", out)
	}
}

func TestUserText_MultiLine(t *testing.T) {
	out := render.UserText("line1\nline2", 0)
	if !strings.Contains(out, "❯ line1") {
		t.Error("missing ❯ prefix on first line")
	}
	if !strings.Contains(out, "  line2") {
		t.Error("missing indented second line")
	}
}

func TestMessage_AssistantText(t *testing.T) {
	msg := session.Message{
		Role:   session.RoleAssistant,
		Blocks: []session.Block{session.TextBlock{Text: "hello"}},
	}
	out := render.Message(msg, render.Options{Width: 80})
	if !strings.Contains(out, "hello") {
		t.Errorf("got %q", out)
	}
	// No role header
	if strings.Contains(out, "assistant") || strings.Contains(out, "●") {
		t.Errorf("unexpected header in %q", out)
	}
}

func TestMessage_UserText(t *testing.T) {
	msg := session.Message{
		Role:   session.RoleUser,
		Blocks: []session.Block{session.TextBlock{Text: "hi"}},
	}
	out := render.Message(msg, render.Options{Width: 80})
	if !strings.Contains(out, "❯") {
		t.Errorf("got %q, want ❯ prefix", out)
	}
}

func TestMessage_ToolCallCollapsed(t *testing.T) {
	tc := session.ToolCall{
		ID:     "abc",
		Name:   "Read",
		Input:  json.RawMessage(`{"file_path":"main.go"}`),
		Result: &session.ToolResult{Content: "content", IsError: false},
	}
	msg := session.Message{
		Role:   session.RoleAssistant,
		Blocks: []session.Block{tc},
	}
	out := render.Message(msg, render.Options{Width: 80})
	if !strings.Contains(out, "⏺") {
		t.Errorf("got %q, want ⏺", out)
	}
	if !strings.Contains(out, "Read") {
		t.Error("missing tool name")
	}
	if !strings.Contains(out, "main.go") {
		t.Error("missing arg")
	}
}

func TestMessage_ToolCallExpanded(t *testing.T) {
	tc := session.ToolCall{
		ID:     "abc",
		Name:   "Read",
		Input:  json.RawMessage(`{"file_path":"main.go"}`),
		Result: &session.ToolResult{Content: "file content", IsError: false},
	}
	msg := session.Message{
		Role:   session.RoleAssistant,
		Blocks: []session.Block{tc},
	}
	out := render.Message(msg, render.Options{Width: 80, ExpandedTools: map[string]bool{"abc": true}})
	if !strings.Contains(out, "│") {
		t.Errorf("got %q, want │ prefix on output", out)
	}
	if !strings.Contains(out, "file content") {
		t.Error("missing output content")
	}
}

func TestMessageText(t *testing.T) {
	msg := session.Message{
		Role:   session.RoleAssistant,
		Blocks: []session.Block{session.TextBlock{Text: "Hello world"}},
	}
	out := render.Message(msg, render.Options{Width: 80})
	if !strings.Contains(out, "Hello world") {
		t.Errorf("message body missing: %s", out)
	}
}

func TestMessageToolCollapsed(t *testing.T) {
	tc := session.ToolCall{
		ID:     "t1",
		Name:   "Read",
		Result: &session.ToolResult{Content: "data", IsError: false},
	}
	msg := session.Message{
		Role:   session.RoleAssistant,
		Blocks: []session.Block{tc},
	}
	out := render.Message(msg, render.Options{Width: 80})
	if !strings.Contains(out, "⏺") {
		t.Errorf("collapsed tool should contain ⏺: %s", out)
	}
	if !strings.Contains(out, "Read") {
		t.Errorf("collapsed tool should contain tool name: %s", out)
	}
}

func TestMessageToolInFlight(t *testing.T) {
	tc := session.ToolCall{
		ID:   "t1",
		Name: "Bash",
		// Result is nil = in-flight
	}
	msg := session.Message{
		Role:   session.RoleAssistant,
		Blocks: []session.Block{tc},
	}
	out := render.Message(msg, render.Options{Width: 80})
	if !strings.Contains(out, "⏺") {
		t.Errorf("in-flight tool should contain ⏺: %s", out)
	}
}

func TestMessageToolExpanded(t *testing.T) {
	tc := session.ToolCall{
		ID:     "t1",
		Name:   "Bash",
		Result: &session.ToolResult{Content: "PASS\nok pkg", IsError: false},
	}
	msg := session.Message{
		Role:   session.RoleAssistant,
		Blocks: []session.Block{tc},
	}
	out := render.Message(msg, render.Options{
		Width:         80,
		ExpandedTools: map[string]bool{"t1": true},
	})
	if !strings.Contains(out, "│") {
		t.Errorf("expanded tool should contain │: %s", out)
	}
	if !strings.Contains(out, "PASS") {
		t.Errorf("expanded tool should contain result content: %s", out)
	}
}
