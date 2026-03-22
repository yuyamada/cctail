package render

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuyamada/cctail/session"
)

func TestExtractArgs_FilePath(t *testing.T) {
	input := json.RawMessage(`{"file_path": "path/to/file.go"}`)
	got := extractArgs(input)
	if got != "path/to/file.go" {
		t.Errorf("got %q", got)
	}
}

func TestExtractArgs_Command(t *testing.T) {
	input := json.RawMessage(`{"command": "go test ./..."}`)
	got := extractArgs(input)
	if got != "go test ./..." {
		t.Errorf("got %q", got)
	}
}

func TestExtractArgs_Pattern(t *testing.T) {
	input := json.RawMessage(`{"pattern": "func.*Error", "path": "session/"}`)
	got := extractArgs(input)
	if got != "func.*Error in session/" {
		t.Errorf("got %q", got)
	}
}

func TestExtractArgs_FallbackAlphabetical(t *testing.T) {
	// "alpha" comes before "beta" alphabetically
	input := json.RawMessage(`{"beta": "b-value", "alpha": "a-value"}`)
	got := extractArgs(input)
	if got != "a-value" {
		t.Errorf("got %q, want a-value", got)
	}
}

func TestExtractArgs_Truncation(t *testing.T) {
	long := strings.Repeat("x", 65) // 65 chars, exceeds 60-char limit
	input := json.RawMessage(`{"file_path": "` + long + `"}`)
	got := extractArgs(input)
	if len([]rune(got)) != 60 {
		t.Errorf("got len %d, want 60", len([]rune(got)))
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("got %q, want trailing …", got)
	}
}

func TestExtractArgs_Empty(t *testing.T) {
	got := extractArgs(json.RawMessage(`{}`))
	if got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestToolLine_AffordanceSuffix(t *testing.T) {
	tc := session.ToolCall{
		ID: "1", Name: "Read",
		Input:  json.RawMessage(`{"file_path":"foo.go"}`),
		Result: &session.ToolResult{Content: "ok", IsError: false},
	}
	collapsed := ToolLine(tc, 80, false)
	if !strings.Contains(collapsed, "[+]") {
		t.Errorf("collapsed tool should show [+]: %q", collapsed)
	}
	expanded := ToolLine(tc, 80, true)
	if !strings.Contains(expanded, "[-]") {
		t.Errorf("expanded tool should show [-]: %q", expanded)
	}
}

func TestToolLine_PendingNoAffordance(t *testing.T) {
	// In-flight tools (no result) should show no [+]/[-] affordance.
	tc := session.ToolCall{ID: "1", Name: "Read", Input: json.RawMessage(`{"file_path":"foo.go"}`)}
	line := ToolLine(tc, 80, false)
	if strings.Contains(line, "[+]") || strings.Contains(line, "[-]") {
		t.Errorf("in-flight tool should not show affordance: %q", line)
	}
}

func TestToolLine_Pending(t *testing.T) {
	tc := session.ToolCall{ID: "1", Name: "Read", Input: json.RawMessage(`{"file_path":"foo.go"}`)}
	line := ToolLine(tc, 80, false)
	if !strings.Contains(line, "Read") {
		t.Error("missing tool name")
	}
	if !strings.Contains(line, "foo.go") {
		t.Error("missing arg")
	}
}

func TestToolLine_Success(t *testing.T) {
	tc := session.ToolCall{
		ID: "1", Name: "Read",
		Input:  json.RawMessage(`{"file_path":"foo.go"}`),
		Result: &session.ToolResult{Content: "ok", IsError: false},
	}
	line := ToolLine(tc, 80, false)
	if !strings.Contains(line, "Read") {
		t.Error("missing tool name")
	}
}

func TestToolLine_Error(t *testing.T) {
	tc := session.ToolCall{
		ID: "1", Name: "Bash",
		Input:  json.RawMessage(`{"command":"bad cmd"}`),
		Result: &session.ToolResult{Content: "error", IsError: true},
	}
	line := ToolLine(tc, 80, false)
	if !strings.Contains(line, "Bash") {
		t.Error("missing tool name")
	}
	if !strings.Contains(line, "bad cmd") {
		t.Error("missing arg")
	}
}

func TestToolCollapsedPreview_ShowsPreviewLines(t *testing.T) {
	content := "line1\nline2\nline3\nline4\nline5"
	tc := session.ToolCall{
		ID:     "1",
		Name:   "Read",
		Input:  json.RawMessage(`{"file_path":"foo.go"}`),
		Result: &session.ToolResult{Content: content, IsError: false},
	}
	out := ToolCollapsedPreview(tc, 80)
	// Should show first previewLineCount=3 lines.
	if !strings.Contains(out, "line1") || !strings.Contains(out, "line2") || !strings.Contains(out, "line3") {
		t.Errorf("expected first 3 lines in preview: %q", out)
	}
	// Should NOT show line4 or line5 (beyond preview window).
	if strings.Contains(out, "line4") || strings.Contains(out, "line5") {
		t.Errorf("preview should not show lines beyond previewLineCount: %q", out)
	}
	// Should show "… +2 lines" for the 2 remaining lines.
	if !strings.Contains(out, "+2 lines") {
		t.Errorf("expected '+2 lines' hint: %q", out)
	}
	// Should show ⎿ prefix.
	if !strings.Contains(out, "⎿") {
		t.Errorf("expected ⎿ prefix: %q", out)
	}
	// Should NOT show [+] affordance.
	if strings.Contains(out, "[+]") {
		t.Errorf("collapsed preview should not show [+] affordance: %q", out)
	}
}

func TestToolCollapsedPreview_ShortResult(t *testing.T) {
	// Result with fewer lines than previewLineCount — no "… +N lines" hint.
	tc := session.ToolCall{
		ID:     "1",
		Name:   "Read",
		Input:  json.RawMessage(`{"file_path":"foo.go"}`),
		Result: &session.ToolResult{Content: "only line", IsError: false},
	}
	out := ToolCollapsedPreview(tc, 80)
	if !strings.Contains(out, "only line") {
		t.Errorf("expected result content: %q", out)
	}
	if strings.Contains(out, "lines") {
		t.Errorf("short result should not show '… +N lines': %q", out)
	}
}

func TestToolCollapsedPreview_InFlight(t *testing.T) {
	// In-flight tool (no result) — no preview, no affordance.
	tc := session.ToolCall{ID: "1", Name: "Bash", Input: json.RawMessage(`{"command":"go test"}`)}
	out := ToolCollapsedPreview(tc, 80)
	if strings.Contains(out, "⎿") {
		t.Errorf("in-flight tool should not show ⎿: %q", out)
	}
	if strings.Contains(out, "[+]") || strings.Contains(out, "[-]") {
		t.Errorf("in-flight tool should not show affordance: %q", out)
	}
}

func TestToolExpanded_ShowsOutput(t *testing.T) {
	tc := session.ToolCall{
		ID: "1", Name: "Read",
		Input:  json.RawMessage(`{"file_path":"foo.go"}`),
		Result: &session.ToolResult{Content: "line1\nline2", IsError: false},
	}
	out := ToolExpanded(tc, 80)
	if !strings.Contains(out, "⎿") {
		t.Error("missing ⎿ prefix")
	}
	if !strings.Contains(out, "line1") || !strings.Contains(out, "line2") {
		t.Error("missing output content")
	}
}
