package session_test

import (
	"os"
	"testing"
	"time"

	"github.com/yuyamada/cctail/session"
)

func TestParseSimple(t *testing.T) {
	f, err := os.Open("testdata/simple.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	msgs, _, err := session.ParseAll(f)
	if err != nil {
		t.Fatalf("ParseAll error: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("want 2 messages, got %d", len(msgs))
	}

	if msgs[0].Role != session.RoleUser {
		t.Errorf("msg[0] role: want User, got %v", msgs[0].Role)
	}
	if msgs[1].Role != session.RoleAssistant {
		t.Errorf("msg[1] role: want Assistant, got %v", msgs[1].Role)
	}
	if len(msgs[1].Blocks) != 1 {
		t.Fatalf("msg[1] blocks: want 1, got %d", len(msgs[1].Blocks))
	}
	tb, ok := msgs[1].Blocks[0].(session.TextBlock)
	if !ok {
		t.Fatalf("msg[1].Blocks[0] is not TextBlock")
	}
	if tb.Text != "Hi there!" {
		t.Errorf("text: want %q, got %q", "Hi there!", tb.Text)
	}
}

func TestParseWithTools(t *testing.T) {
	f, err := os.Open("testdata/with_tools.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	msgs, _, err := session.ParseAll(f)
	if err != nil {
		t.Fatalf("ParseAll error: %v", err)
	}

	// User message with tool_result is merged into the assistant message's ToolCall
	// The parser should produce 2 logical messages: user text + assistant with paired tool call
	assistantMsg := msgs[1]
	if len(assistantMsg.Blocks) != 2 {
		t.Fatalf("assistant blocks: want 2 (text + tool_call), got %d", len(assistantMsg.Blocks))
	}
	tc, ok := assistantMsg.Blocks[1].(session.ToolCall)
	if !ok {
		t.Fatalf("block[1] is not ToolCall")
	}
	if tc.Name != "Bash" {
		t.Errorf("tool name: want Bash, got %s", tc.Name)
	}
	if tc.Result == nil {
		t.Fatal("ToolCall.Result is nil, want paired result")
	}
	if tc.Result.Content != "PASS" {
		t.Errorf("result content: want PASS, got %s", tc.Result.Content)
	}
	if tc.Result.IsError {
		t.Errorf("result IsError: want false, got true")
	}
}

func TestParseInflightTool(t *testing.T) {
	f, err := os.Open("testdata/inflight_tool.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	msgs, _, err := session.ParseAll(f)
	if err != nil {
		t.Fatalf("ParseAll error: %v", err)
	}

	tc, ok := msgs[0].Blocks[0].(session.ToolCall)
	if !ok {
		t.Fatal("block[0] is not ToolCall")
	}
	if tc.Result != nil {
		t.Errorf("in-flight ToolCall.Result should be nil")
	}
}

func TestParseTimestamp(t *testing.T) {
	f, err := os.Open("testdata/simple.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	msgs, _, _ := session.ParseAll(f)
	want := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	if !msgs[0].Timestamp.Equal(want) {
		t.Errorf("timestamp: want %v, got %v", want, msgs[0].Timestamp)
	}
}

func TestParseLine(t *testing.T) {
	p := session.NewParser()
	line := []byte(`{"type":"user","uuid":"u1","timestamp":"2024-01-01T12:00:00Z","message":{"role":"user","content":"hello"}}`)
	msg, isToolResult, err := p.ParseLine(line)
	if err != nil {
		t.Fatalf("ParseLine error: %v", err)
	}
	if isToolResult {
		t.Error("user text message should not be isToolResult")
	}
	if msg.Role != session.RoleUser {
		t.Errorf("role: want User, got %v", msg.Role)
	}
}

func TestParseCommandBlock(t *testing.T) {
	f, err := os.Open("testdata/with_command.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	msgs, _, err := session.ParseAll(f)
	if err != nil {
		t.Fatalf("ParseAll error: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("want 1 message, got %d", len(msgs))
	}
	cb, ok := msgs[0].Blocks[0].(session.CommandBlock)
	if !ok {
		t.Fatalf("block[0] is not CommandBlock, got %T", msgs[0].Blocks[0])
	}
	if cb.Name != "/clear" {
		t.Errorf("command name: want /clear, got %q", cb.Name)
	}
}

func TestParseCaveatSuppressed(t *testing.T) {
	f, err := os.Open("testdata/with_caveat.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	msgs, _, err := session.ParseAll(f)
	if err != nil {
		t.Fatalf("ParseAll error: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("caveat block should be suppressed: got %d messages", len(msgs))
	}
}

func TestParseUsage(t *testing.T) {
	f, err := os.Open("testdata/with_usage.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	msgs, _, err := session.ParseAll(f)
	if err != nil {
		t.Fatalf("ParseAll error: %v", err)
	}
	if len(msgs) != 4 {
		t.Fatalf("want 4 messages, got %d", len(msgs))
	}

	// User messages should have zero usage.
	if msgs[0].Usage.Total() != 0 {
		t.Errorf("user message should have zero usage, got %+v", msgs[0].Usage)
	}

	// First assistant message.
	u1 := msgs[1].Usage
	if u1.InputTokens != 100 || u1.OutputTokens != 25 {
		t.Errorf("msg[1] usage: want in=100 out=25, got %+v", u1)
	}
	if u1.CacheCreationTokens != 500 || u1.CacheReadTokens != 200 {
		t.Errorf("msg[1] cache: want create=500 read=200, got %+v", u1)
	}

	// Second assistant message.
	u2 := msgs[3].Usage
	if u2.InputTokens != 150 || u2.OutputTokens != 10 {
		t.Errorf("msg[3] usage: want in=150 out=10, got %+v", u2)
	}
	if u2.CacheReadTokens != 700 {
		t.Errorf("msg[3] cache read: want 700, got %d", u2.CacheReadTokens)
	}
}

func TestParseContinuation(t *testing.T) {
	f, err := os.Open("testdata/with_continuation.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	msgs, _, err := session.ParseAll(f)
	if err != nil {
		t.Fatalf("ParseAll error: %v", err)
	}

	// u1, (a1+a2 merged), a3 = 3 messages
	if len(msgs) != 3 {
		t.Fatalf("want 3 messages (a1+a2 merged), got %d", len(msgs))
	}

	// Merged assistant should have 2 blocks: text + tool_use.
	merged := msgs[1]
	if len(merged.Blocks) != 2 {
		t.Fatalf("merged message should have 2 blocks, got %d", len(merged.Blocks))
	}
	if _, ok := merged.Blocks[0].(session.TextBlock); !ok {
		t.Errorf("first block should be TextBlock, got %T", merged.Blocks[0])
	}
	if tc, ok := merged.Blocks[1].(session.ToolCall); !ok || tc.Name != "Bash" {
		t.Errorf("second block should be ToolCall(Bash), got %T", merged.Blocks[1])
	}

	// Usage is last-entry-wins (output_tokens is cumulative).
	if merged.Usage.OutputTokens != 50 {
		t.Errorf("merged output tokens: want 50 (last entry), got %d", merged.Usage.OutputTokens)
	}

	// Third message (a3) is a new turn — not merged.
	if msgs[2].Usage.OutputTokens != 20 {
		t.Errorf("msg[2] output tokens: want 20, got %d", msgs[2].Usage.OutputTokens)
	}
}

func TestParseMalformedLine(t *testing.T) {
	f, err := os.Open("testdata/with_malformed.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	msgs, _, err := session.ParseAll(f)
	if err != nil {
		t.Fatalf("ParseAll should not error on malformed lines: %v", err)
	}
	// The malformed line is skipped; the two valid lines are returned.
	if len(msgs) != 2 {
		t.Errorf("want 2 messages (malformed line skipped), got %d", len(msgs))
	}
}
