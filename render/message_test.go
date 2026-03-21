package render_test

import (
	"strings"
	"testing"
	"time"

	"github.com/yuyamada/cctail/render"
	"github.com/yuyamada/cctail/session"
)

func baseMsg(role session.Role, blocks ...session.Block) session.Message {
	return session.Message{
		UUID:      "test",
		Timestamp: time.Date(2024, 1, 1, 12, 34, 1, 0, time.UTC),
		Role:      role,
		Blocks:    blocks,
	}
}

func TestMessageHeader(t *testing.T) {
	msg := baseMsg(session.RoleUser, session.TextBlock{Text: "hello"})
	out := render.Message(msg, render.Options{Width: 80})
	if !strings.Contains(out, "User") {
		t.Errorf("header should contain role User: %s", out)
	}
	if !strings.Contains(out, "12:34") {
		t.Errorf("header should contain time 12:34: %s", out)
	}
}

func TestMessageText(t *testing.T) {
	msg := baseMsg(session.RoleAssistant, session.TextBlock{Text: "Hello world"})
	out := render.Message(msg, render.Options{Width: 80})
	if !strings.Contains(out, "Hello world") {
		t.Errorf("message body missing: %s", out)
	}
}

func TestMessageMinimalMode(t *testing.T) {
	tc := session.ToolCall{Name: "Bash", Result: &session.ToolResult{Content: "ok"}}
	msg := baseMsg(session.RoleAssistant,
		session.TextBlock{Text: "Sure! Let me..."},
		tc,
	)
	out := render.Message(msg, render.Options{Width: 30, Minimal: true})
	if !strings.Contains(out, "• Bash") {
		t.Errorf("minimal mode should render tool as bullet: %s", out)
	}
	// Text should be truncated to first line only.
	lines := strings.Split(strings.TrimSpace(out), "\n")
	textFound := false
	for _, l := range lines {
		if strings.Contains(l, "Sure! Let me...") {
			textFound = true
		}
	}
	if !textFound {
		t.Errorf("first line of text should appear in minimal mode: %s", out)
	}
}


func TestMessageToolCollapsed(t *testing.T) {
	tc := session.ToolCall{
		ID:     "t1",
		Name:   "Read",
		Result: &session.ToolResult{Content: "data", IsError: false},
	}
	msg := baseMsg(session.RoleAssistant, tc)
	out := render.Message(msg, render.Options{Width: 80})
	if !strings.Contains(out, "▶") {
		t.Errorf("collapsed tool should contain ▶: %s", out)
	}
	if !strings.Contains(out, "Read") {
		t.Errorf("collapsed tool should contain tool name: %s", out)
	}
	if !strings.Contains(out, "[ok]") {
		t.Errorf("collapsed success tool should contain [ok]: %s", out)
	}
}

func TestMessageToolInFlight(t *testing.T) {
	tc := session.ToolCall{
		ID:   "t1",
		Name: "Bash",
		// Result is nil = in-flight
	}
	msg := baseMsg(session.RoleAssistant, tc)
	out := render.Message(msg, render.Options{Width: 80})
	if !strings.Contains(out, "⟳") {
		t.Errorf("in-flight tool should contain ⟳: %s", out)
	}
	if strings.Contains(out, "[ok]") || strings.Contains(out, "[err]") {
		t.Errorf("in-flight tool should not have status badge: %s", out)
	}
}

func TestMessageToolExpanded(t *testing.T) {
	tc := session.ToolCall{
		ID:     "t1",
		Name:   "Bash",
		Result: &session.ToolResult{Content: "PASS\nok pkg", IsError: false},
	}
	msg := baseMsg(session.RoleAssistant, tc)
	out := render.Message(msg, render.Options{
		Width:         80,
		ExpandedTools: map[string]bool{"t1": true},
	})
	if !strings.Contains(out, "▼") {
		t.Errorf("expanded tool should contain ▼: %s", out)
	}
	if !strings.Contains(out, "PASS") {
		t.Errorf("expanded tool should contain result content: %s", out)
	}
}

func TestMessageToolFocused(t *testing.T) {
	tc := session.ToolCall{
		ID:     "t1",
		Name:   "Read",
		Result: &session.ToolResult{Content: "data"},
	}
	msg := baseMsg(session.RoleAssistant, tc)
	focused := render.Message(msg, render.Options{Width: 80, FocusedTool: "t1"})
	notFocused := render.Message(msg, render.Options{Width: 80})
	if focused == notFocused {
		t.Errorf("focused and unfocused renders should differ")
	}
}

func TestMessageAssistantHeader(t *testing.T) {
	msg := baseMsg(session.RoleAssistant, session.TextBlock{Text: "hello"})
	out := render.Message(msg, render.Options{Width: 80})
	if !strings.Contains(out, "Assistant") {
		t.Errorf("header should contain role Assistant: %s", out)
	}
}
