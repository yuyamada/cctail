package session_test

import (
	"bytes"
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

// TestWatcherAfterParseAll simulates the real startup sequence:
// ParseAll reads existing content, then the watcher picks up newly appended lines.
// This ensures the hand-off between ParseAll and NewWatcher loses no lines.
func TestWatcherAfterParseAll(t *testing.T) {
	// Use testdata/simple.jsonl as the existing session content.
	existing, err := os.ReadFile("testdata/simple.jsonl")
	if err != nil {
		t.Fatal(err)
	}

	f, err := os.CreateTemp("", "cctail-after-parse-*.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	f.Write(existing)
	f.Close()

	// Step 1: ParseAll reads existing content (mirrors main.go startup).
	fh, err := os.Open(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	msgs, _, err := session.ParseAll(fh)
	fh.Close()
	if err != nil {
		t.Fatalf("ParseAll: %v", err)
	}
	if len(msgs) == 0 {
		t.Fatal("ParseAll returned no messages from testdata/simple.jsonl")
	}

	// Step 2: Start watcher from EOF (mirrors main.go).
	w, err := session.NewWatcher(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	// Step 3: Append a new line — this is the "Claude Code wrote a new message" event.
	newLine := bytes.TrimRight(existing, "\n")
	newLine = bytes.SplitN(newLine, []byte("\n"), 2)[0]
	newLine = append(newLine, '\n') // use first line only
	appendToFile(t, f.Name(), string(newLine))

	select {
	case line := <-w.Lines():
		if len(line) == 0 {
			t.Error("watcher received empty line after ParseAll handoff")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout: watcher did not emit new line after ParseAll handoff")
	}
}

// TestWatcherDetectionLag measures the time from file write to channel receive.
// This is reported via t.Log so it appears with -v; it does not assert a threshold.
func TestWatcherDetectionLag(t *testing.T) {
	f, err := os.CreateTemp("", "cctail-lag-*.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	f.Close()

	w, err := session.NewWatcher(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	const rounds = 5
	var total time.Duration
	for i := 0; i < rounds; i++ {
		time.Sleep(10 * time.Millisecond) // let watcher settle
		start := time.Now()
		appendToFile(t, f.Name(), singleLineJSONL)
		select {
		case <-w.Lines():
			lag := time.Since(start)
			total += lag
			t.Logf("round %d: lag=%v", i+1, lag)
		case <-time.After(3 * time.Second):
			t.Fatalf("round %d: timeout waiting for line", i+1)
		}
	}
	t.Logf("average lag over %d rounds: %v (mode=%v)", rounds, total/rounds, func() string {
		if w.IsPolling() {
			return "poll"
		}
		return "fsnotify"
	}())
}

// TestWatcherReceivesAllLines verifies that when multiple lines are appended at
// once, every line is emitted — none are silently dropped.
func TestWatcherReceivesAllLines(t *testing.T) {
	const n = 20
	f, err := os.CreateTemp("", "cctail-all-*.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	f.Close()

	w, err := session.NewWatcher(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	// Write n lines in one append.
	var batch string
	for i := 0; i < n; i++ {
		batch += singleLineJSONL
	}
	appendToFile(t, f.Name(), batch)

	received := 0
	timeout := time.After(3 * time.Second)
	for received < n {
		select {
		case line, ok := <-w.Lines():
			if !ok {
				t.Fatalf("channel closed after %d/%d lines", received, n)
			}
			if len(line) == 0 {
				t.Error("received empty line")
			}
			received++
		case <-timeout:
			t.Fatalf("timeout: received %d/%d lines", received, n)
		}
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
