package session_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yuyamada/cctail/session"
)

func TestToolCallHasSubSession(t *testing.T) {
	tc := session.ToolCall{
		ID:   "t1",
		Name: "Agent",
	}
	if tc.SubSession != nil {
		t.Error("SubSession should be nil by default")
	}
	tc.SubSession = &session.SubSession{
		Path:    "/tmp/test.jsonl",
		ShortID: "abc1234",
	}
	if tc.SubSession.Path != "/tmp/test.jsonl" {
		t.Errorf("SubSession.Path: want /tmp/test.jsonl, got %s", tc.SubSession.Path)
	}
}

func TestBuildSubAgentIndex(t *testing.T) {
	dir := t.TempDir()

	// Parent session — no parentToolUseID
	parentJSONL := `{"type":"user","uuid":"u1","timestamp":"2024-01-01T12:00:00Z","message":{"role":"user","content":"hi"}}` + "\n"
	os.WriteFile(filepath.Join(dir, "parent-session-1234.jsonl"), []byte(parentJSONL), 0644)

	// Sub-agent session — has parentToolUseID
	childJSONL := `{"parentToolUseID":"tool-abc-123","type":"user","uuid":"u2","timestamp":"2024-01-01T12:00:01Z","message":{"role":"user","content":"sub task"}}` + "\n"
	os.WriteFile(filepath.Join(dir, "child-session-5678.jsonl"), []byte(childJSONL), 0644)

	// Another sub-agent session
	child2JSONL := `{"parentToolUseID":"tool-def-456","type":"user","uuid":"u3","timestamp":"2024-01-01T12:00:02Z","message":{"role":"user","content":"sub task 2"}}` + "\n"
	os.WriteFile(filepath.Join(dir, "child2-session-9abc.jsonl"), []byte(child2JSONL), 0644)

	idx, err := session.BuildSubAgentIndex(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(idx) != 2 {
		t.Fatalf("want 2 entries, got %d", len(idx))
	}
	if idx["tool-abc-123"] != filepath.Join(dir, "child-session-5678.jsonl") {
		t.Errorf("tool-abc-123: got %s", idx["tool-abc-123"])
	}
	if idx["tool-def-456"] != filepath.Join(dir, "child2-session-9abc.jsonl") {
		t.Errorf("tool-def-456: got %s", idx["tool-def-456"])
	}
}

func TestBuildSubAgentIndexEmptyDir(t *testing.T) {
	dir := t.TempDir()
	idx, err := session.BuildSubAgentIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx) != 0 {
		t.Errorf("want 0 entries, got %d", len(idx))
	}
}

func TestParseAllFromPath(t *testing.T) {
	dir := t.TempDir()
	content := `{"type":"user","uuid":"u1","timestamp":"2024-01-01T12:00:00Z","message":{"role":"user","content":"hello"}}
{"type":"assistant","uuid":"a1","timestamp":"2024-01-01T12:00:01Z","message":{"role":"assistant","content":[{"type":"text","text":"world"}]}}
`
	path := filepath.Join(dir, "test.jsonl")
	os.WriteFile(path, []byte(content), 0644)

	msgs, err := session.ParseAllFromPath(path)
	if err != nil {
		t.Fatal(err)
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
}

func TestParseAllFromPathNotFound(t *testing.T) {
	_, err := session.ParseAllFromPath("/nonexistent/path.jsonl")
	if err == nil {
		t.Error("want error for nonexistent file, got nil")
	}
}
