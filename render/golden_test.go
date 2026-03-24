package render_test

// Golden file tests for the render package.
//
// Golden files capture the exact terminal output of key render functions.
// If a change modifies the visual output intentionally, regenerate with:
//
//	go test ./render/... -update
//
// All golden files live in render/testdata/*.golden

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuyamada/cctail/render"
	"github.com/yuyamada/cctail/session"
)

var update = flag.Bool("update", false, "update golden files")

// goldenPath returns the path for a named golden file.
func goldenPath(name string) string {
	return filepath.Join("testdata", name+".golden")
}

// checkGolden compares got against the named golden file.
// When -update is set, it writes got to the golden file instead.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := goldenPath(name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("mkdir testdata: %v", err)
		}
		if err := os.WriteFile(path, []byte(got), 0644); err != nil {
			t.Fatalf("write golden %s: %v", path, err)
		}
		t.Logf("updated golden file: %s", path)
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v (run with -update to create)", path, err)
	}
	if got != string(want) {
		t.Errorf("golden mismatch for %s:\ngot:\n%s\nwant:\n%s", name, got, string(want))
	}
}

func TestGolden_UserText(t *testing.T) {
	out := render.UserText("hello world", 60)
	checkGolden(t, "user_text_single_line", out)
}

func TestGolden_UserText_MultiLine(t *testing.T) {
	out := render.UserText("first line\nsecond line\nthird line", 60)
	checkGolden(t, "user_text_multi_line", out)
}

func TestGolden_AssistantText(t *testing.T) {
	out := render.AssistantText("This is an assistant reply with **bold** text.", 60)
	checkGolden(t, "assistant_text", out)
}

func TestGolden_RenderMarkdown_Table(t *testing.T) {
	md := "| Name | Value | Notes |\n|------|-------|-------|\n| foo | 42 | short |\n| bar | 1234 | longer value |"
	out := render.RenderMarkdown(md, 80)
	checkGolden(t, "render_markdown_table", out)
}

func TestGolden_RenderMarkdown_CodeBlock(t *testing.T) {
	md := "Here is some code:\n\n```go\nfunc hello() string {\n\treturn \"world\"\n}\n```\n\nEnd."
	out := render.RenderMarkdown(md, 80)
	checkGolden(t, "render_markdown_code_block", out)
}

func TestGolden_Message_AssistantWithTool(t *testing.T) {
	tc := session.ToolCall{
		ID:     "tool-1",
		Name:   "Bash",
		Input:  json.RawMessage(`{"command":"echo hello"}`),
		Result: &session.ToolResult{Content: "hello\n", IsError: false},
	}
	msg := session.Message{
		Role: session.RoleAssistant,
		Blocks: []session.Block{
			session.TextBlock{Text: "Let me run that command."},
			tc,
		},
	}
	out := render.Message(msg, render.Options{Width: 80})
	// Strip any trailing newline differences for stability.
	out = strings.TrimRight(out, "\n")
	checkGolden(t, "message_assistant_with_tool", out)
}

func TestGolden_Message_User(t *testing.T) {
	msg := session.Message{
		Role:   session.RoleUser,
		Blocks: []session.Block{session.TextBlock{Text: "What is 2+2?"}},
	}
	out := render.Message(msg, render.Options{Width: 80})
	out = strings.TrimRight(out, "\n")
	checkGolden(t, "message_user", out)
}
