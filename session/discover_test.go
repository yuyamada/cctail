package session_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuyamada/cctail/session"
)

func TestEncodeProjectPath(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"/Users/yuyamada/workspace/myapp", "-Users-yuyamada-workspace-myapp"},
		{"/foo/bar", "-foo-bar"},
		{"/single", "-single"},
	}
	for _, c := range cases {
		got := session.EncodeProjectPath(c.input)
		if got != c.want {
			t.Errorf("EncodeProjectPath(%q) = %q, want %q", c.input, got, c.want)
		}
	}
}

func TestDiscoverSingleSession(t *testing.T) {
	dir := t.TempDir()
	writeJSONL(t, filepath.Join(dir, "abc1234.jsonl"), singleLineJSONL)

	sessions, err := session.DiscoverInDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("want 1 session, got %d", len(sessions))
	}
	if sessions[0].ShortID != "abc1234" {
		t.Errorf("ShortID: want abc1234, got %s", sessions[0].ShortID)
	}
}

func TestDiscoverMultipleSessions(t *testing.T) {
	dir := t.TempDir()
	writeJSONL(t, filepath.Join(dir, "aaa0001.jsonl"), singleLineJSONL)
	p2 := filepath.Join(dir, "bbb0002.jsonl")
	writeJSONL(t, p2, singleLineJSONL)
	future := time.Now().Add(time.Second)
	os.Chtimes(p2, future, future)

	sessions, err := session.DiscoverInDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("want 2 sessions, got %d", len(sessions))
	}
	// Newest first.
	if sessions[0].ShortID != "bbb0002" {
		t.Errorf("first session should be newest, got %s", sessions[0].ShortID)
	}
}

func TestDiscoverActive(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "abc1234.jsonl")
	writeJSONL(t, p, singleLineJSONL)
	sessions, _ := session.DiscoverInDir(dir)
	if !sessions[0].Active {
		t.Errorf("newly written file should be active")
	}
}

func TestDiscoverMessageCount(t *testing.T) {
	dir := t.TempDir()
	content := singleLineJSONL + singleLineJSONL + singleLineJSONL
	writeJSONL(t, filepath.Join(dir, "abc1234.jsonl"), content)

	sessions, err := session.DiscoverInDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if sessions[0].MessageCount != 3 {
		t.Errorf("MessageCount: want 3, got %d", sessions[0].MessageCount)
	}
}

func TestDiscoverProjectName(t *testing.T) {
	// Simulate the encoded directory name Claude Code uses.
	// e.g. /Users/yuyamada/workspace/myapp → -Users-yuyamada-workspace-myapp
	dir := t.TempDir()
	// Create a subdirectory with an encoded name.
	encodedDir := filepath.Join(dir, "-Users-yuyamada-workspace-myapp")
	os.MkdirAll(encodedDir, 0755)
	writeJSONL(t, filepath.Join(encodedDir, "abc1234.jsonl"), singleLineJSONL)

	sessions, err := session.DiscoverInDir(encodedDir)
	if err != nil {
		t.Fatal(err)
	}
	if sessions[0].ProjectName != "myapp" {
		t.Errorf("ProjectName: want myapp, got %s", sessions[0].ProjectName)
	}
}

func writeJSONL(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

const singleLineJSONL = `{"type":"user","uuid":"u1","timestamp":"2024-01-01T12:00:00Z","message":{"role":"user","content":"hi"}}` + "\n"
