package render_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuyamada/cctail/render"
	"github.com/yuyamada/cctail/session"
)

func TestToolExpandedWithSubSession(t *testing.T) {
	tc := session.ToolCall{
		ID:     "agent-1",
		Name:   "Agent",
		Input:  json.RawMessage(`{"description":"explore code","prompt":"find files"}`),
		Result: &session.ToolResult{Content: "Done"},
		SubSession: &session.SubSession{
			ShortID: "abc1234",
			Messages: []session.Message{
				{
					UUID: "sub-u1",
					Role: session.RoleUser,
					Blocks: []session.Block{
						session.TextBlock{Text: "find files"},
					},
				},
				{
					UUID: "sub-a1",
					Role: session.RoleAssistant,
					Blocks: []session.Block{
						session.TextBlock{Text: "Found 3 files."},
						session.ToolCall{
							ID:     "sub-tool-1",
							Name:   "Bash",
							Input:  json.RawMessage(`{"command":"ls"}`),
							Result: &session.ToolResult{Content: "file1\nfile2\nfile3"},
						},
					},
				},
			},
		},
	}

	opts := render.Options{
		Width:         80,
		ExpandedTools: map[string]bool{"agent-1": true},
		RootDir:       "/project",
		Depth:         0,
	}
	got := render.Message(
		session.Message{UUID: "m1", Role: session.RoleAssistant, Blocks: []session.Block{tc}},
		opts,
	)

	// Should contain the sub-session content
	if !strings.Contains(got, "Found 3 files") {
		t.Error("expanded Agent should contain sub-session text")
	}
	if !strings.Contains(got, "Found 3 files") {
		t.Error("sub-session content should be present")
	}
	if !strings.Contains(got, "▌") {
		t.Error("sub-session should have dim ▌ nesting marker")
	}
}

func TestToolCollapsedAgentWithSubSession(t *testing.T) {
	tc := session.ToolCall{
		ID:     "agent-2",
		Name:   "Agent",
		Input:  json.RawMessage(`{"description":"review code"}`),
		Result: &session.ToolResult{Content: "Review complete"},
		SubSession: &session.SubSession{
			ShortID:   "def5678",
			AgentType: "feature-dev:code-reviewer",
			Messages:  []session.Message{},
		},
	}

	got := render.ToolCollapsedPreview(tc, 80, "/project")
	// Should show agent type as indicator
	if !strings.Contains(got, "feature-dev:code-reviewer") {
		t.Error("collapsed Agent with sub-session should show AgentType indicator")
	}
}

func TestAgentWithoutSubSession(t *testing.T) {
	tc := session.ToolCall{
		ID:     "agent-3",
		Name:   "Agent",
		Input:  json.RawMessage(`{"description":"do something"}`),
		Result: &session.ToolResult{Content: "Result text"},
	}

	got := render.ToolCollapsedPreview(tc, 80, "/project")
	// Should render normally without sub-session indicator
	if strings.Contains(got, "sub-session") {
		t.Error("Agent without sub-session should not show indicator")
	}
}
