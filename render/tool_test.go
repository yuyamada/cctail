package render

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/yuyamada/cctail/session"
)

func TestExtractArgs_FilePath(t *testing.T) {
	input := json.RawMessage(`{"file_path": "path/to/file.go"}`)
	got := extractArgs(input, "")
	if got != "path/to/file.go" {
		t.Errorf("got %q", got)
	}
}

func TestExtractArgs_Command(t *testing.T) {
	input := json.RawMessage(`{"command": "go test ./..."}`)
	got := extractArgs(input, "")
	if got != "go test ./..." {
		t.Errorf("got %q", got)
	}
}

func TestExtractArgs_Pattern(t *testing.T) {
	input := json.RawMessage(`{"pattern": "func.*Error", "path": "session/"}`)
	got := extractArgs(input, "")
	if got != "func.*Error in session/" {
		t.Errorf("got %q", got)
	}
}

func TestExtractArgs_FallbackAlphabetical(t *testing.T) {
	// "alpha" comes before "beta" alphabetically
	input := json.RawMessage(`{"beta": "b-value", "alpha": "a-value"}`)
	got := extractArgs(input, "")
	if got != "a-value" {
		t.Errorf("got %q, want a-value", got)
	}
}

func TestExtractArgs_Truncation(t *testing.T) {
	long := strings.Repeat("x", 65) // 65 chars, exceeds 60-char limit
	input := json.RawMessage(`{"file_path": "` + long + `"}`)
	got := extractArgs(input, "")
	if len([]rune(got)) != 60 {
		t.Errorf("got len %d, want 60", len([]rune(got)))
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("got %q, want trailing …", got)
	}
}

func TestExtractArgs_Empty(t *testing.T) {
	got := extractArgs(json.RawMessage(`{}`), "")
	if got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestToolLine_Pending(t *testing.T) {
	tc := session.ToolCall{ID: "1", Name: "Read", Input: json.RawMessage(`{"file_path":"foo.go"}`)}
	line := ToolLine(tc, 80, "")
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
	line := ToolLine(tc, 80, "")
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
	line := ToolLine(tc, 80, "")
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
		Name:   "Bash",
		Input:  json.RawMessage(`{"command":"echo hi"}`),
		Result: &session.ToolResult{Content: content, IsError: false},
	}
	out := ToolCollapsedPreview(tc, 80, "")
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
}

func TestToolCollapsedPreview_EmptyResult(t *testing.T) {
	tc := session.ToolCall{
		ID:     "1",
		Name:   "Bash",
		Input:  json.RawMessage(`{"command":"true"}`),
		Result: &session.ToolResult{Content: "", IsError: false},
	}
	out := ToolCollapsedPreview(tc, 80, "")
	if !strings.Contains(out, "No output") {
		t.Errorf("empty result should show 'No output': %q", out)
	}
	if !strings.Contains(out, "⎿") {
		t.Errorf("empty result should still show ⎿ prefix: %q", out)
	}
}

func TestToolCollapsedPreview_ShortResult(t *testing.T) {
	// Result with fewer lines than previewLineCount — no "… +N lines" hint.
	tc := session.ToolCall{
		ID:     "1",
		Name:   "Bash",
		Input:  json.RawMessage(`{"command":"echo hi"}`),
		Result: &session.ToolResult{Content: "only line", IsError: false},
	}
	out := ToolCollapsedPreview(tc, 80, "")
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
	out := ToolCollapsedPreview(tc, 80, "")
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
	out := ToolExpanded(tc, 80, "", 0)
	if !strings.Contains(out, "⎿") {
		t.Error("missing ⎿ prefix")
	}
	if !strings.Contains(out, "line1") || !strings.Contains(out, "line2") {
		t.Error("missing output content")
	}
}

func TestToolExpanded_PaginatesLongOutput(t *testing.T) {
	// Build output with 200 lines.
	var lines []string
	for i := 0; i < 200; i++ {
		lines = append(lines, fmt.Sprintf("line%d", i))
	}
	tc := session.ToolCall{
		ID: "1", Name: "Bash",
		Input:  json.RawMessage(`{"command":"seq 200"}`),
		Result: &session.ToolResult{Content: strings.Join(lines, "\n"), IsError: false},
	}

	// With maxLines=50, should truncate and show hint.
	out := ToolExpanded(tc, 80, "", 50)
	if !strings.Contains(out, "line0") {
		t.Error("should show first line")
	}
	if strings.Contains(out, "line50") {
		t.Error("should not show line 50 when maxLines=50")
	}
	if !strings.Contains(out, "+150 lines") {
		t.Errorf("should show remaining count hint, got: %q", out)
	}
	if !strings.Contains(out, "press O") {
		t.Error("should show O key hint")
	}

	// With maxLines=0, should show all.
	outFull := ToolExpanded(tc, 80, "", 0)
	if !strings.Contains(outFull, "line199") {
		t.Error("maxLines=0 should show all lines")
	}
	if strings.Contains(outFull, "+") && strings.Contains(outFull, "lines") {
		t.Error("maxLines=0 should not show truncation hint")
	}
}

func TestToolCollapsedPreview_EditShowsDiff(t *testing.T) {
	diffCache = map[string]diffCacheEntry{}
	tc := session.ToolCall{
		ID:   "1",
		Name: "Edit",
		Input: json.RawMessage(`{
			"file_path": "render/tool.go",
			"old_string": "shown := previewLineCount",
			"new_string": "shown := previewLineCount\nif tc.Name == \"Read\" {\n\tshown = 0\n}"
		}`),
		Result: &session.ToolResult{
			Content: "The file render/tool.go has been updated successfully.",
			IsError: false,
		},
	}
	out := ToolCollapsedPreview(tc, 80, "")
	// Should show ⎿ and summary line
	if !strings.Contains(out, "⎿") {
		t.Errorf("expected ⎿ in diff output: %q", out)
	}
	if !strings.Contains(out, "Added") {
		t.Errorf("expected 'Added' summary: %q", out)
	}
	// Should show the inserted lines with +
	if !strings.Contains(out, "+") {
		t.Errorf("expected '+' for inserted lines: %q", out)
	}
	// Should NOT show the generic success message
	if strings.Contains(out, "has been updated successfully") {
		t.Errorf("should not show generic success message: %q", out)
	}
}

func TestToolExpanded_EditShowsFullDiff(t *testing.T) {
	diffCache = map[string]diffCacheEntry{}
	tc := session.ToolCall{
		ID:   "1",
		Name: "Edit",
		Input: json.RawMessage(`{
			"file_path": "foo.go",
			"old_string": "a\nb\nc",
			"new_string": "a\nx\nc"
		}`),
		Result: &session.ToolResult{Content: "The file foo.go has been updated successfully.", IsError: false},
	}
	out := ToolExpanded(tc, 80, "", 0)
	if !strings.Contains(out, "Added 1 line") || !strings.Contains(out, "Removed 1 line") {
		t.Errorf("expected add/remove summary: %q", out)
	}
	if !strings.Contains(out, "+") {
		t.Errorf("expected '+' for added line: %q", out)
	}
	if !strings.Contains(out, "-") {
		t.Errorf("expected '-' for removed line: %q", out)
	}
}

func TestToolCollapsedPreview_EditError_ShowsNormalContent(t *testing.T) {
	diffCache = map[string]diffCacheEntry{}
	tc := session.ToolCall{
		ID:   "1",
		Name: "Edit",
		Input: json.RawMessage(`{
			"file_path": "foo.go",
			"old_string": "x",
			"new_string": "y"
		}`),
		Result: &session.ToolResult{Content: "string not found in file", IsError: true},
	}
	out := ToolCollapsedPreview(tc, 80, "")
	// Error results fall through to normal rendering
	if !strings.Contains(out, "string not found in file") {
		t.Errorf("expected error message in output: %q", out)
	}
}

func TestToolCollapsedPreview_WriteShowsDiff(t *testing.T) {
	diffCache = map[string]diffCacheEntry{}
	tc := session.ToolCall{
		ID:    "1",
		Name:  "Write",
		Input: json.RawMessage(`{"file_path":"new.go","content":"package main\n\nfunc main() {}"}`),
		Result: &session.ToolResult{
			Content: "The file new.go has been created successfully.",
			IsError: false,
		},
	}
	out := ToolCollapsedPreview(tc, 80, "")
	if !strings.Contains(out, "Added") {
		t.Errorf("expected 'Added' summary for Write: %q", out)
	}
	if !strings.Contains(out, "+") {
		t.Errorf("expected '+' lines for Write: %q", out)
	}
}

func TestDisplayToolName_MCP(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"mcp__github__create_issue", "github › create_issue"},
		{"mcp__claude_ai_Notion__notion-search", "claude_ai_Notion › notion-search"},
		{"mcp__slack__post_message", "slack › post_message"},
		{"mcp__simple", "simple"}, // no second __ separator
	}
	for _, c := range cases {
		got := displayToolName(c.input)
		if got != c.want {
			t.Errorf("displayToolName(%q) = %q, want %q", c.input, got, c.want)
		}
	}
}

func TestExtractMCPArgs(t *testing.T) {
	input := json.RawMessage(`{"owner":"yuyamada","repo":"cctail","title":"Bug report"}`)
	got := extractMCPArgs(input)
	// Keys sorted: owner, repo, title
	if !strings.Contains(got, "owner=") || !strings.Contains(got, "repo=") || !strings.Contains(got, "title=") {
		t.Errorf("expected key=value pairs, got %q", got)
	}
}

func TestToolLine_MCP(t *testing.T) {
	tc := session.ToolCall{
		ID:    "1",
		Name:  "mcp__github__create_issue",
		Input: json.RawMessage(`{"owner":"yuyamada","repo":"cctail","title":"Bug"}`),
	}
	line := ToolLine(tc, 120, "")
	if !strings.Contains(line, "github › create_issue") {
		t.Errorf("expected MCP display name in line: %q", line)
	}
}
