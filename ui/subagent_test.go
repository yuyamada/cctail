package ui_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuyamada/cctail/session"
	"github.com/yuyamada/cctail/ui"
)

func TestModelSubAgentIndex(t *testing.T) {
	cfg := ui.Config{Width: 80, Height: 24}
	m := ui.NewModel(cfg)

	// Manually set index (BuildSubAgentIndex is tested in session package)
	m.SetSubAgentIndex(session.SubAgentIndex{
		"toolu_agent001": "/tmp/agent-abc.jsonl",
	})

	if !m.HasSubAgent("toolu_agent001") {
		t.Error("should detect sub-agent for toolu_agent001")
	}
	if m.HasSubAgent("nonexistent-id") {
		t.Error("should not detect sub-agent for nonexistent ID")
	}
}

func TestToggleExpandLoadsSubSession(t *testing.T) {
	dir := t.TempDir()

	childJSONL := `{"parentToolUseID":"agent-tool-1","type":"user","uuid":"u2","timestamp":"2024-01-01T12:00:02Z","message":{"role":"user","content":"sub task"}}
{"type":"assistant","uuid":"a2","timestamp":"2024-01-01T12:00:03Z","message":{"role":"assistant","content":[{"type":"text","text":"sub result"}]}}
`
	childPath := filepath.Join(dir, "child-abcdefg.jsonl")
	os.WriteFile(childPath, []byte(childJSONL), 0644)

	cfg := ui.Config{Width: 80, Height: 24}
	m := ui.NewModel(cfg)
	m.SetSubAgentIndex(session.SubAgentIndex{"agent-tool-1": childPath})
	m.LoadMessages([]session.Message{
		{
			UUID: "m1",
			Role: session.RoleAssistant,
			Blocks: []session.Block{
				session.ToolCall{
					ID:     "agent-tool-1",
					Name:   "Agent",
					Input:  json.RawMessage(`{"description":"explore"}`),
					Result: &session.ToolResult{Content: "done"},
				},
			},
		},
	})

	m.SetFocusedID("agent-tool-1")
	m.ToggleExpandFocused()

	tc := m.FindToolCallInMessages("agent-tool-1")
	if tc == nil {
		t.Fatal("ToolCall not found")
	}
	if tc.SubSession == nil {
		t.Fatal("SubSession should be loaded after expand")
	}
	if len(tc.SubSession.Messages) != 2 {
		t.Errorf("want 2 sub-session messages, got %d", len(tc.SubSession.Messages))
	}
}

func TestExpandedAgentShowsSubSessionContent(t *testing.T) {
	dir := t.TempDir()
	childJSONL := `{"parentToolUseID":"agent-tool-2","type":"user","uuid":"u2","timestamp":"2024-01-01T12:00:02Z","message":{"role":"user","content":"sub task"}}
{"type":"assistant","uuid":"a2","timestamp":"2024-01-01T12:00:03Z","message":{"role":"assistant","content":[{"type":"text","text":"sub result text"}]}}
`
	childPath := filepath.Join(dir, "child-xyzxyzx.jsonl")
	os.WriteFile(childPath, []byte(childJSONL), 0644)

	cfg := ui.Config{Width: 80, Height: 24}
	m := ui.NewModel(cfg)
	m.SetSubAgentIndex(session.SubAgentIndex{"agent-tool-2": childPath})
	m.LoadMessages([]session.Message{
		{
			UUID: "m1",
			Role: session.RoleAssistant,
			Blocks: []session.Block{
				session.ToolCall{
					ID:     "agent-tool-2",
					Name:   "Agent",
					Input:  json.RawMessage(`{"description":"review"}`),
					Result: &session.ToolResult{Content: "done"},
				},
			},
		},
	})

	m.SetFocusedID("agent-tool-2")
	m.ToggleExpandFocused()

	content := m.ViewportContent()
	if !strings.Contains(content, "sub result text") {
		t.Error("expanded viewport should contain sub-session text 'sub result text'")
	}
}

func TestSubSessionBlocksInBlockOrder(t *testing.T) {
	dir := t.TempDir()
	childJSONL := `{"parentToolUseID":"agent-tool-3","type":"user","uuid":"u2","timestamp":"2024-01-01T12:00:02Z","message":{"role":"user","content":"sub task"}}
{"type":"assistant","uuid":"a2","timestamp":"2024-01-01T12:00:03Z","message":{"role":"assistant","content":[{"type":"text","text":"sub result"},{"type":"tool_use","id":"sub-bash-1","name":"Bash","input":{"command":"ls"}}]}}
`
	childPath := filepath.Join(dir, "child-navtest.jsonl")
	os.WriteFile(childPath, []byte(childJSONL), 0644)

	cfg := ui.Config{Width: 80, Height: 24}
	m := ui.NewModel(cfg)
	m.SetSubAgentIndex(session.SubAgentIndex{"agent-tool-3": childPath})
	m.LoadMessages([]session.Message{
		{
			UUID: "m1",
			Role: session.RoleAssistant,
			Blocks: []session.Block{
				session.ToolCall{
					ID:     "agent-tool-3",
					Name:   "Agent",
					Input:  json.RawMessage(`{"description":"nav test"}`),
					Result: &session.ToolResult{Content: "done"},
				},
			},
		},
	})

	m.SetFocusedID("agent-tool-3")
	m.ToggleExpandFocused()

	ids := m.BlockOrder()
	found := false
	for _, id := range ids {
		if strings.HasPrefix(id, "sub:") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("blockOrder should include sub-session block IDs prefixed with 'sub:', got %v", ids)
	}
}
