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
	if !strings.Contains(out, "❯") {
		t.Errorf("missing ❯ marker: %q", out)
	}
	if !strings.Contains(out, "hello world") {
		t.Errorf("missing text: %q", out)
	}
}

func TestUserText_MultiLine(t *testing.T) {
	out := render.UserText("line1\nline2", 0)
	if !strings.Contains(out, "❯") {
		t.Error("missing ❯ prefix on first line")
	}
	if !strings.Contains(out, "line1") {
		t.Error("missing line1 text on first line")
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
	// No role header text
	if strings.Contains(out, "assistant") {
		t.Errorf("unexpected role header in %q", out)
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
	if !strings.Contains(out, "⎿") {
		t.Errorf("got %q, want ⎿ prefix on output", out)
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
	if !strings.Contains(out, "⎿") {
		t.Errorf("expanded tool should contain ⎿: %s", out)
	}
	if !strings.Contains(out, "PASS") {
		t.Errorf("expanded tool should contain result content: %s", out)
	}
}

// --- highlightTags (tested via UserText) ---

func TestUserText_TagsPreserved(t *testing.T) {
	out := render.UserText("<system-reminder>foo</system-reminder>", 0)
	if !strings.Contains(out, "system-reminder") {
		t.Errorf("tag text should be preserved in output: %q", out)
	}
}

func TestUserText_TagWithAttributes(t *testing.T) {
	out := render.UserText(`<tag attr="val">content</tag>`, 0)
	if !strings.Contains(out, "content") {
		t.Errorf("content after tag should be preserved: %q", out)
	}
}

func TestUserText_NoTags(t *testing.T) {
	out := render.UserText("plain text", 0)
	if !strings.Contains(out, "plain text") {
		t.Errorf("plain text should be unchanged: %q", out)
	}
}

// --- renderMarkdown (tested via Message with assistant role) ---

func assistantMsg(text string) session.Message {
	return session.Message{
		Role:   session.RoleAssistant,
		Blocks: []session.Block{session.TextBlock{Text: text}},
	}
}

func TestRenderMarkdown_Header1(t *testing.T) {
	out := render.Message(assistantMsg("# Title"), render.Options{Width: 80})
	if !strings.Contains(out, "Title") {
		t.Errorf("h1 text should appear in output: %q", out)
	}
}

func TestRenderMarkdown_Header2(t *testing.T) {
	out := render.Message(assistantMsg("## Subtitle"), render.Options{Width: 80})
	if !strings.Contains(out, "Subtitle") {
		t.Errorf("h2 text should appear in output: %q", out)
	}
}

func TestRenderMarkdown_Header3(t *testing.T) {
	out := render.Message(assistantMsg("### Section"), render.Options{Width: 80})
	if !strings.Contains(out, "Section") {
		t.Errorf("h3 text should appear in output: %q", out)
	}
}

func TestRenderMarkdown_Bold(t *testing.T) {
	out := render.Message(assistantMsg("**important**"), render.Options{Width: 80})
	if !strings.Contains(out, "important") {
		t.Errorf("bold text should appear in output: %q", out)
	}
}

func TestRenderMarkdown_BoldUnderscore(t *testing.T) {
	out := render.Message(assistantMsg("__important__"), render.Options{Width: 80})
	if !strings.Contains(out, "important") {
		t.Errorf("bold __ text should appear in output: %q", out)
	}
}

func TestRenderMarkdown_Italic(t *testing.T) {
	out := render.Message(assistantMsg("*emphasis*"), render.Options{Width: 80})
	if !strings.Contains(out, "emphasis") {
		t.Errorf("italic text should appear in output: %q", out)
	}
}

func TestRenderMarkdown_InlineCode(t *testing.T) {
	out := render.Message(assistantMsg("`myFunc()`"), render.Options{Width: 80})
	if !strings.Contains(out, "myFunc()") {
		t.Errorf("inline code content should appear in output: %q", out)
	}
}

func TestRenderMarkdown_CodeBlock(t *testing.T) {
	out := render.Message(assistantMsg("```\nfoo bar\n```"), render.Options{Width: 80})
	if !strings.Contains(out, "foo bar") {
		t.Errorf("code block content should appear in output: %q", out)
	}
}

func TestRenderMarkdown_MultipleCodeBlocks(t *testing.T) {
	text := "before\n```\nblock1\n```\nmiddle\n```\nblock2\n```\nafter"
	out := render.Message(assistantMsg(text), render.Options{Width: 80})
	for _, want := range []string{"before", "block1", "middle", "block2", "after"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output: %q", want, out)
		}
	}
}

func TestRenderMarkdown_EmptyString(t *testing.T) {
	out := render.Message(assistantMsg(""), render.Options{Width: 80})
	// Should not panic; may produce empty or whitespace-only output
	_ = out
}

func TestRenderMarkdown_PlainText(t *testing.T) {
	out := render.Message(assistantMsg("just plain text"), render.Options{Width: 80})
	if !strings.Contains(out, "just plain text") {
		t.Errorf("plain text should pass through unchanged: %q", out)
	}
}

// --- SkillLine ---

func TestSkillLine_ContainsBulletAndName(t *testing.T) {
	sk := session.SkillBlock{ID: "skill-0", Name: "superpowers:brainstorming", Content: "Base directory for this skill: /path"}
	out := render.SkillLine(sk)
	if !strings.Contains(out, "⏺") {
		t.Errorf("SkillLine should contain ⏺: %q", out)
	}
	if !strings.Contains(out, "Skill") {
		t.Errorf("SkillLine should contain 'Skill': %q", out)
	}
	if !strings.Contains(out, "superpowers:brainstorming") {
		t.Errorf("SkillLine should contain skill name: %q", out)
	}
}

// --- SkillExpanded ---

func TestSkillExpanded_ContainsHeaderAndContent(t *testing.T) {
	sk := session.SkillBlock{ID: "skill-0", Name: "test:skill", Content: "Base directory for this skill: /path\nline2\nline3"}
	out := render.SkillExpanded(sk, 80)
	if !strings.Contains(out, "⏺") {
		t.Errorf("SkillExpanded should contain ⏺: %q", out)
	}
	if !strings.Contains(out, "⎿") {
		t.Errorf("SkillExpanded should contain ⎿ on first content line: %q", out)
	}
	if !strings.Contains(out, "line2") {
		t.Errorf("SkillExpanded should contain content: %q", out)
	}
}

func TestSkillExpanded_TrimsTrailingNewlines(t *testing.T) {
	sk := session.SkillBlock{ID: "skill-0", Name: "test:skill", Content: "content\n\n"}
	out := render.SkillExpanded(sk, 80)
	if strings.HasSuffix(out, "\n\n") {
		t.Errorf("SkillExpanded should trim trailing newlines: %q", out)
	}
}

func TestCommandLine_ContainsMarkerAndName(t *testing.T) {
	cb := session.CommandBlock{ID: "command-0", Name: "/clear"}
	out := render.CommandLine(cb, 80)
	if !strings.Contains(out, "❯") {
		t.Errorf("CommandLine should contain ❯ marker: %q", out)
	}
	if !strings.Contains(out, "/clear") {
		t.Errorf("CommandLine should contain command name: %q", out)
	}
}

func TestMessage_CommandBlock(t *testing.T) {
	cb := session.CommandBlock{ID: "command-0", Name: "/clear"}
	msg := session.Message{
		Role:   session.RoleUser,
		Blocks: []session.Block{cb},
	}
	out := render.Message(msg, render.Options{Width: 80})
	if !strings.Contains(out, "❯") {
		t.Errorf("Message with CommandBlock should contain ❯: %q", out)
	}
	if !strings.Contains(out, "/clear") {
		t.Errorf("Message with CommandBlock should contain command name: %q", out)
	}
}

func TestTokenUsageLine(t *testing.T) {
	// in: shows ContextTokens() = InputTokens + CacheReadTokens + CacheCreationTokens
	usage := session.Usage{InputTokens: 3, OutputTokens: 567, CacheReadTokens: 20000, CacheCreationTokens: 1231}
	out := render.TokenUsageLine(usage)
	// 3 + 20000 + 1231 = 21234 → "21.2k"
	if !strings.Contains(out, "in:21.2k") {
		t.Errorf("expected in:21.2k (context tokens), got %q", out)
	}
	if !strings.Contains(out, "out:567") {
		t.Errorf("expected out:567, got %q", out)
	}
}

func TestTokenUsageLineZero(t *testing.T) {
	usage := session.Usage{}
	out := render.TokenUsageLine(usage)
	if out != "" {
		t.Errorf("expected empty string for zero usage, got %q", out)
	}
}
