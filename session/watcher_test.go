package session_test

import (
	"os"
	"testing"
	"time"

	"github.com/yuyamada/cctail/session"
)

func TestWatcherReceivesNewLines(t *testing.T) {
	f, err := os.CreateTemp("", "cctail-*.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())

	f.WriteString(singleLineJSONL)
	f.Close()

	w, err := session.NewWatcher(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	time.Sleep(50 * time.Millisecond)
	appendToFile(t, f.Name(), singleLineJSONL)

	select {
	case line := <-w.Lines():
		if len(line) == 0 {
			t.Error("received empty line")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for new line from watcher")
	}
}

func TestWatcherSkipsExistingContent(t *testing.T) {
	f, err := os.CreateTemp("", "cctail-*.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	f.WriteString(singleLineJSONL + singleLineJSONL)
	f.Close()

	w, err := session.NewWatcher(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	select {
	case line := <-w.Lines():
		t.Errorf("expected no lines for existing content, got: %s", line)
	case <-time.After(200 * time.Millisecond):
		// Good — nothing received.
	}
}

func TestWatcherPollingFallback(t *testing.T) {
	f, err := os.CreateTemp("", "cctail-poll-*.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	f.Close()

	t.Setenv("CCTAIL_FORCE_POLL", "1")
	w, err := session.NewWatcher(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if !w.IsPolling() {
		t.Error("CCTAIL_FORCE_POLL=1 should enable polling mode")
	}

	appendToFile(t, f.Name(), singleLineJSONL)
	select {
	case line := <-w.Lines():
		if len(line) == 0 {
			t.Error("polling watcher received empty line")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for line in polling mode")
	}
}

func appendToFile(t *testing.T, path, content string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.WriteString(content)
}
