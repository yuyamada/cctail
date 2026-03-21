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
