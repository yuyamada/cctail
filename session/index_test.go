package session_test

import (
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
