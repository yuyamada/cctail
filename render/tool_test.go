package render_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuyamada/cctail/render"
	"github.com/yuyamada/cctail/session"
)

func newTC(name string, result *session.ToolResult) session.ToolCall {
	return session.ToolCall{
		ID:     "t1",
		Name:   name,
		Input:  json.RawMessage(`{"command":"go test"}`),
		Result: result,
	}
}

func TestToolCollapsed(t *testing.T) {
	tc := newTC("Bash", &session.ToolResult{Content: "PASS", IsError: false})
	out := render.ToolLine(tc, false, 80)
	if !strings.Contains(out, "▶") {
		t.Errorf("collapsed tool should contain ▶, got: %s", out)
	}
	if !strings.Contains(out, "Bash") {
		t.Errorf("tool name missing: %s", out)
	}
	if !strings.Contains(out, "[ok]") {
		t.Errorf("[ok] badge missing: %s", out)
	}
}

func TestToolCollapsedError(t *testing.T) {
	tc := newTC("Bash", &session.ToolResult{Content: "FAIL", IsError: true})
	out := render.ToolLine(tc, false, 80)
	if !strings.Contains(out, "[err]") {
		t.Errorf("[err] badge missing: %s", out)
	}
}

func TestToolInFlight(t *testing.T) {
	tc := newTC("Read", nil)
	out := render.ToolLine(tc, false, 80)
	if !strings.Contains(out, "⟳") {
		t.Errorf("in-flight tool should contain ⟳, got: %s", out)
	}
	if strings.Contains(out, "[ok]") || strings.Contains(out, "[err]") {
		t.Errorf("in-flight tool should have no badge: %s", out)
	}
}

func TestToolExpanded(t *testing.T) {
	tc := newTC("Bash", &session.ToolResult{Content: "PASS\nok pkg", IsError: false})
	out := render.ToolExpanded(tc, 80)
	if !strings.Contains(out, "▼") {
		t.Errorf("expanded tool should contain ▼: %s", out)
	}
	if !strings.Contains(out, "PASS") {
		t.Errorf("expanded tool should contain result content: %s", out)
	}
}

func TestToolFocused(t *testing.T) {
	tc := newTC("Read", &session.ToolResult{Content: "data", IsError: false})
	focused := render.ToolLine(tc, true, 80)
	notFocused := render.ToolLine(tc, false, 80)
	if focused == notFocused {
		t.Errorf("focused and unfocused renders should differ")
	}
}
