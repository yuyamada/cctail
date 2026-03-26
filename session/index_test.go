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

// setupSubagentFixture creates a parent session JSONL with agent_progress entries
// and a subagents/ directory with sub-agent JSONL + meta files.
func setupSubagentFixture(t *testing.T) (parentPath string) {
	t.Helper()
	dir := t.TempDir()
	sessionID := "test-session-1234567"

	// Parent session JSONL with Agent tool_use and agent_progress entries
	parentJSONL := `{"type":"user","uuid":"u1","timestamp":"2024-01-01T12:00:00Z","message":{"role":"user","content":"explore code"}}
{"type":"assistant","uuid":"a1","timestamp":"2024-01-01T12:00:01Z","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_agent001","name":"Agent","input":{"description":"explore codebase"}}]}}
{"type":"progress","parentToolUseID":"toolu_agent001","toolUseID":"agent_msg_001","data":{"type":"agent_progress","agentId":"a1b2c3d4e5f6g7h8i"},"uuid":"p1","timestamp":"2024-01-01T12:00:02Z"}
{"type":"assistant","uuid":"a2","timestamp":"2024-01-01T12:00:10Z","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_agent002","name":"Agent","input":{"description":"review tests"}}]}}
{"type":"progress","parentToolUseID":"toolu_agent002","toolUseID":"agent_msg_002","data":{"type":"agent_progress","agentId":"z9y8x7w6v5u4t3s2r"},"uuid":"p2","timestamp":"2024-01-01T12:00:11Z"}
`
	parentPath = filepath.Join(dir, sessionID+".jsonl")
	os.WriteFile(parentPath, []byte(parentJSONL), 0644)

	// Create subagents directory
	subDir := filepath.Join(dir, sessionID, "subagents")
	os.MkdirAll(subDir, 0755)

	// Sub-agent 1: a1b2c3d4e5f6g7h8i
	child1 := `{"type":"user","uuid":"c1-u1","timestamp":"2024-01-01T12:00:03Z","message":{"role":"user","content":"explore"}}
{"type":"assistant","uuid":"c1-a1","timestamp":"2024-01-01T12:00:04Z","message":{"role":"assistant","content":[{"type":"text","text":"Found files."}]}}
`
	os.WriteFile(filepath.Join(subDir, "agent-a1b2c3d4e5f6g7h8i.jsonl"), []byte(child1), 0644)
	os.WriteFile(filepath.Join(subDir, "agent-a1b2c3d4e5f6g7h8i.meta.json"),
		[]byte(`{"agentType":"feature-dev:code-explorer","description":"explore codebase"}`), 0644)

	// Sub-agent 2: z9y8x7w6v5u4t3s2r
	child2 := `{"type":"user","uuid":"c2-u1","timestamp":"2024-01-01T12:00:12Z","message":{"role":"user","content":"review"}}
{"type":"assistant","uuid":"c2-a1","timestamp":"2024-01-01T12:00:13Z","message":{"role":"assistant","content":[{"type":"text","text":"Tests pass."}]}}
`
	os.WriteFile(filepath.Join(subDir, "agent-z9y8x7w6v5u4t3s2r.jsonl"), []byte(child2), 0644)
	os.WriteFile(filepath.Join(subDir, "agent-z9y8x7w6v5u4t3s2r.meta.json"),
		[]byte(`{"agentType":"feature-dev:code-reviewer","description":"review tests"}`), 0644)

	return parentPath
}

func TestBuildSubAgentIndex(t *testing.T) {
	parentPath := setupSubagentFixture(t)

	idx, err := session.BuildSubAgentIndex(parentPath)
	if err != nil {
		t.Fatal(err)
	}

	if len(idx) != 2 {
		t.Fatalf("want 2 entries, got %d", len(idx))
	}

	// Agent tool_use id "toolu_agent001" -> sub-agent a1b2c3d4e5f6g7h8i
	path1, ok := idx["toolu_agent001"]
	if !ok {
		t.Fatal("index should contain toolu_agent001")
	}
	if filepath.Base(path1) != "agent-a1b2c3d4e5f6g7h8i.jsonl" {
		t.Errorf("toolu_agent001: want agent-a1b2c3d4e5f6g7h8i.jsonl, got %s", filepath.Base(path1))
	}

	// Agent tool_use id "toolu_agent002" -> sub-agent z9y8x7w6v5u4t3s2r
	path2, ok := idx["toolu_agent002"]
	if !ok {
		t.Fatal("index should contain toolu_agent002")
	}
	if filepath.Base(path2) != "agent-z9y8x7w6v5u4t3s2r.jsonl" {
		t.Errorf("toolu_agent002: want agent-z9y8x7w6v5u4t3s2r.jsonl, got %s", filepath.Base(path2))
	}
}

func TestBuildSubAgentIndexNoSubagentsDir(t *testing.T) {
	dir := t.TempDir()
	sessionPath := filepath.Join(dir, "nosubs-1234567.jsonl")
	os.WriteFile(sessionPath, []byte(`{"type":"user","uuid":"u1","timestamp":"2024-01-01T12:00:00Z","message":{"role":"user","content":"hi"}}`+"\n"), 0644)

	idx, err := session.BuildSubAgentIndex(sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx) != 0 {
		t.Errorf("want 0 entries, got %d", len(idx))
	}
}

func TestReadSubAgentMeta(t *testing.T) {
	parentPath := setupSubagentFixture(t)
	idx, _ := session.BuildSubAgentIndex(parentPath)

	path := idx["toolu_agent001"]
	meta := session.ReadSubAgentMeta(path)
	if meta.AgentType != "feature-dev:code-explorer" {
		t.Errorf("AgentType: want feature-dev:code-explorer, got %s", meta.AgentType)
	}
	if meta.Description != "explore codebase" {
		t.Errorf("Description: want 'explore codebase', got %s", meta.Description)
	}
}

func TestReadSubAgentMetaMissing(t *testing.T) {
	meta := session.ReadSubAgentMeta("/nonexistent/agent-foo.jsonl")
	if meta.AgentType != "" || meta.Description != "" {
		t.Error("missing meta should return zero value")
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
}

func TestParseAllFromPathNotFound(t *testing.T) {
	_, err := session.ParseAllFromPath("/nonexistent/path.jsonl")
	if err == nil {
		t.Error("want error for nonexistent file, got nil")
	}
}
