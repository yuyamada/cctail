package render_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuyamada/cctail/render"
	"github.com/yuyamada/cctail/session"
)

// BenchmarkRenderMarkdown_Plain benchmarks rendering a plain text paragraph.
func BenchmarkRenderMarkdown_Plain(b *testing.B) {
	text := strings.Repeat("This is a line of plain text that needs to be rendered. ", 10)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = render.RenderMarkdown(text, 80)
	}
}

// BenchmarkRenderMarkdown_WithCode benchmarks rendering markdown containing a code block.
func BenchmarkRenderMarkdown_WithCode(b *testing.B) {
	md := "Here is some Go code:\n\n```go\npackage main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"hello, world\")\n}\n```\n\nThe function above prints a greeting."
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = render.RenderMarkdown(md, 80)
	}
}

// BenchmarkRenderMarkdown_Table benchmarks table rendering with 5 columns and 20 rows.
func BenchmarkRenderMarkdown_Table(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("| Name | Type | Size | Modified | Notes |\n")
	sb.WriteString("|------|------|------|----------|-------|\n")
	for i := 0; i < 20; i++ {
		sb.WriteString("| file.go | Go source | 4.2 KB | 2024-01-01 | main package |\n")
	}
	md := sb.String()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = render.RenderMarkdown(md, 120)
	}
}

// BenchmarkMessage_UserText benchmarks rendering a user message.
func BenchmarkMessage_UserText(b *testing.B) {
	msg := session.Message{
		Role:   session.RoleUser,
		Blocks: []session.Block{session.TextBlock{Text: "Please help me debug this Go function that's returning unexpected results."}},
	}
	opts := render.Options{Width: 80}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = render.Message(msg, opts)
	}
}

// BenchmarkMessage_AssistantWithTools benchmarks rendering an assistant message with tool calls.
func BenchmarkMessage_AssistantWithTools(b *testing.B) {
	tc := session.ToolCall{
		ID:    "bench-tool-1",
		Name:  "Bash",
		Input: json.RawMessage(`{"command":"go test ./... -race -count=1"}`),
		Result: &session.ToolResult{
			Content: strings.Repeat("ok  github.com/yuyamada/cctail/render\n", 5),
			IsError: false,
		},
	}
	msg := session.Message{
		Role: session.RoleAssistant,
		Blocks: []session.Block{
			session.TextBlock{Text: "Let me run the tests to check for any issues."},
			tc,
			session.TextBlock{Text: "All tests passed. The implementation looks correct."},
		},
	}
	opts := render.Options{Width: 80}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = render.Message(msg, opts)
	}
}

// BenchmarkUserText benchmarks the UserText helper directly.
func BenchmarkUserText(b *testing.B) {
	text := "This is a multi-line user message.\nIt has several lines.\nEach needs to be rendered correctly."
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = render.UserText(text, 80)
	}
}
