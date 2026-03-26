# Sub-Agent Session Linking Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Allow users to inline-expand Agent tool_use blocks to see the full sub-agent session history, with recursive expand/collapse support.

**Architecture:** Extend `ToolCall` with a `SubSession` pointer populated lazily on expand. A new `SubAgentIndex` (built at session load from first-line scans) maps `parentToolUseID → path`. Rendering uses the existing expand/collapse pattern with depth-based indentation.

**Tech Stack:** Go, Bubble Tea, lipgloss, existing session/render/ui packages.

---

### Task 1: Add SubSession type and ToolCall field

**Files:**
- Modify: `session/types.go:39-44`

- [ ] **Step 1: Write the failing test**

Create `session/index_test.go`:

```go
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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./session/ -run TestToolCallHasSubSession -v`
Expected: FAIL — `session.SubSession` undefined

- [ ] **Step 3: Add SubSession type and ToolCall.SubSession field**

In `session/types.go`, add after the `ToolResult` struct:

```go
// SubSession holds a lazily-parsed sub-agent session linked via parentToolUseID.
type SubSession struct {
	Path     string    // full path to the .jsonl file
	ShortID  string    // first 7 chars of the filename stem
	Messages []Message // parsed messages (populated on first expand)
}
```

In the `ToolCall` struct, add one field:

```go
type ToolCall struct {
	ID         string
	Name       string
	Input      json.RawMessage
	Result     *ToolResult // nil = in-flight
	SubSession *SubSession // non-nil when a linked sub-agent session exists
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./session/ -run TestToolCallHasSubSession -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add session/types.go session/index_test.go
git commit -m "feat(session): add SubSession type and ToolCall.SubSession field"
```

---

### Task 2: Build sub-agent index from JSONL first lines

**Files:**
- Create: `session/index.go`
- Modify: `session/index_test.go`

- [ ] **Step 1: Write the failing test**

Append to `session/index_test.go`:

```go
import (
	"os"
	"path/filepath"
)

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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./session/ -run TestBuildSubAgentIndex -v`
Expected: FAIL — `session.BuildSubAgentIndex` undefined

- [ ] **Step 3: Implement BuildSubAgentIndex**

Create `session/index.go`:

```go
package session

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// SubAgentIndex maps parentToolUseID to the sub-agent session file path.
type SubAgentIndex map[string]string

// rawFirstLine is a lightweight struct to extract parentToolUseID from
// the first line of a JSONL session file.
type rawFirstLine struct {
	ParentToolUseID string `json:"parentToolUseID"`
}

// BuildSubAgentIndex scans the first line of every .jsonl file in dir and
// builds an index mapping parentToolUseID to the session file path.
// Files without parentToolUseID (parent sessions) are skipped.
func BuildSubAgentIndex(dir string) (SubAgentIndex, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	idx := make(SubAgentIndex)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		ptid, err := readParentToolUseID(path)
		if err != nil || ptid == "" {
			continue
		}
		idx[ptid] = path
	}
	return idx, nil
}

// readParentToolUseID reads only the first line of the file and extracts
// the parentToolUseID field. Returns "" if the field is absent.
func readParentToolUseID(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	if !scanner.Scan() {
		return "", scanner.Err()
	}

	var fl rawFirstLine
	if err := json.Unmarshal(scanner.Bytes(), &fl); err != nil {
		return "", err
	}
	return fl.ParentToolUseID, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./session/ -run TestBuildSubAgentIndex -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add session/index.go session/index_test.go
git commit -m "feat(session): add BuildSubAgentIndex for parentToolUseID lookup"
```

---

### Task 3: Add ParseAllFromPath convenience function

**Files:**
- Modify: `session/parser.go`
- Modify: `session/index_test.go`

- [ ] **Step 1: Write the failing test**

Append to `session/index_test.go`:

```go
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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./session/ -run TestParseAllFromPath -v`
Expected: FAIL — `session.ParseAllFromPath` undefined

- [ ] **Step 3: Add ParseAllFromPath to parser.go**

Append to `session/parser.go`:

```go
// ParseAllFromPath opens a JSONL file and parses all messages.
// This is a convenience wrapper around ParseAll for loading sub-agent sessions.
func ParseAllFromPath(path string) ([]Message, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	msgs, _, err := ParseAll(f)
	return msgs, err
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./session/ -run TestParseAllFromPath -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add session/parser.go session/index_test.go
git commit -m "feat(session): add ParseAllFromPath convenience function"
```

---

### Task 4: Add Depth to render.Options and indent helpers

**Files:**
- Modify: `render/message.go:32-37`
- Create: `render/indent.go`
- Modify: `render/message_test.go` (append test)

- [ ] **Step 1: Write the failing test**

Create `render/indent_test.go`:

```go
package render

import (
	"strings"
	"testing"
)

func TestIndentBlock(t *testing.T) {
	input := "line1\nline2\nline3\n"
	got := IndentBlock(input, 1)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "│ ") {
			t.Errorf("line %d: want prefix '│ ', got %q", i, line)
		}
	}
}

func TestIndentBlockDepth2(t *testing.T) {
	input := "line1\nline2\n"
	got := IndentBlock(input, 2)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "│ │ ") {
			t.Errorf("line %d: want prefix '│ │ ', got %q", i, line)
		}
	}
}

func TestIndentBlockZeroDepth(t *testing.T) {
	input := "line1\nline2\n"
	got := IndentBlock(input, 0)
	if got != input {
		t.Errorf("depth 0 should return input unchanged, got %q", got)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./render/ -run TestIndentBlock -v`
Expected: FAIL — `render.IndentBlock` undefined

- [ ] **Step 3: Add Depth field and IndentBlock function**

Add `Depth` to `render/message.go` Options:

```go
type Options struct {
	Width         int
	ExpandedTools map[string]bool
	RootDir       string
	Depth         int // nesting depth for sub-agent inline rendering (0 = top-level)
}
```

Create `render/indent.go`:

```go
package render

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const indentWidth = 2 // "│ " = 2 visual chars per depth level

var styleIndentBorder = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

// IndentBlock prefixes each line with depth levels of "│ " border.
// Returns the input unchanged when depth is 0.
func IndentBlock(s string, depth int) string {
	if depth <= 0 {
		return s
	}
	prefix := strings.Repeat(styleIndentBorder.Render("│")+" ", depth)
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./render/ -run TestIndentBlock -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add render/message.go render/indent.go render/indent_test.go
git commit -m "feat(render): add Depth to Options and IndentBlock helper"
```

---

### Task 5: Render sub-agent session inline in ToolExpanded

**Files:**
- Modify: `render/tool.go`
- Modify: `render/message.go:527-536`
- Create: `render/subsession_test.go`

- [ ] **Step 1: Write the failing test**

Create `render/subsession_test.go`:

```go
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
		ID:   "agent-1",
		Name: "Agent",
		Input: json.RawMessage(`{"description":"explore code","prompt":"find files"}`),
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
	// Should contain indent border
	if !strings.Contains(got, "│") {
		t.Error("sub-session content should have indent border")
	}
}

func TestToolCollapsedAgentWithSubSession(t *testing.T) {
	tc := session.ToolCall{
		ID:     "agent-2",
		Name:   "Agent",
		Input:  json.RawMessage(`{"description":"review code"}`),
		Result: &session.ToolResult{Content: "Review complete"},
		SubSession: &session.SubSession{
			ShortID:  "def5678",
			Messages: []session.Message{},
		},
	}

	got := render.ToolCollapsedPreview(tc, 80, "/project")
	// Should show sub-session indicator
	if !strings.Contains(got, "def5678") {
		t.Error("collapsed Agent with sub-session should show ShortID indicator")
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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./render/ -run TestToolExpandedWithSubSession -v`
Expected: FAIL — sub-session content not rendered

- [ ] **Step 3: Add sub-session rendering to ToolCollapsedPreview and Message**

In `render/tool.go`, modify `ToolLine` to show indicator for Agent with SubSession. Add after the existing `line` variable assembly (after line 177):

```go
// Show sub-session indicator for Agent tool_use with linked sub-agent session.
if tc.Name == "Agent" && tc.SubSession != nil {
	line += " " + styleDim.Render("[sub-session: "+tc.SubSession.ShortID+"]")
}
```

In `render/message.go`, modify the `session.ToolCall` case in `Message()` to handle sub-session rendering when expanded. Replace the existing tool call rendering block (lines 527-536):

```go
case session.ToolCall:
	if b.Name == "Skill" {
		break
	}
	if opts.ExpandedTools[b.ID] {
		if b.Name == "Agent" && b.SubSession != nil {
			// Render Agent header + sub-session messages inline
			sb.WriteString(ToolExpanded(b, opts.Width, opts.RootDir, 0))
			sb.WriteString("\n")
			childOpts := Options{
				Width:         opts.Width - indentWidth,
				ExpandedTools: opts.ExpandedTools,
				RootDir:       opts.RootDir,
				Depth:         opts.Depth + 1,
			}
			for _, childMsg := range b.SubSession.Messages {
				childRendered := Message(childMsg, childOpts)
				if childRendered != "" {
					sb.WriteString(IndentBlock(childRendered, opts.Depth+1))
				}
			}
		} else {
			sb.WriteString(ToolExpanded(b, opts.Width, opts.RootDir, 0))
			sb.WriteString("\n")
		}
	} else {
		sb.WriteString(ToolCollapsedPreview(b, opts.Width, opts.RootDir))
		sb.WriteString("\n")
	}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./render/ -run "TestToolExpandedWithSubSession|TestToolCollapsedAgentWithSubSession|TestAgentWithoutSubSession" -v`
Expected: PASS

- [ ] **Step 5: Run all existing render tests to check for regressions**

Run: `go test ./render/ -v`
Expected: All PASS

- [ ] **Step 6: Commit**

```bash
git add render/tool.go render/message.go render/subsession_test.go
git commit -m "feat(render): render sub-agent sessions inline with depth indentation"
```

---

### Task 6: Wire sub-agent index into UI model

**Files:**
- Modify: `ui/model.go`

- [ ] **Step 1: Write the failing test**

Create `ui/subagent_test.go`:

```go
package ui_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yuyamada/cctail/session"
	"github.com/yuyamada/cctail/ui"
)

func TestModelSubAgentIndex(t *testing.T) {
	dir := t.TempDir()

	// Create parent session
	parentJSONL := `{"type":"user","uuid":"u1","timestamp":"2024-01-01T12:00:00Z","message":{"role":"user","content":"hi"}}
{"type":"assistant","uuid":"a1","timestamp":"2024-01-01T12:00:01Z","message":{"role":"assistant","content":[{"type":"tool_use","id":"agent-tool-1","name":"Agent","input":{"description":"explore"}}]}}
`
	parentPath := filepath.Join(dir, "parent-1234567.jsonl")
	os.WriteFile(parentPath, []byte(parentJSONL), 0644)

	// Create child session linked to agent-tool-1
	childJSONL := `{"parentToolUseID":"agent-tool-1","type":"user","uuid":"u2","timestamp":"2024-01-01T12:00:02Z","message":{"role":"user","content":"sub task"}}
{"type":"assistant","uuid":"a2","timestamp":"2024-01-01T12:00:03Z","message":{"role":"assistant","content":[{"type":"text","text":"sub result"}]}}
`
	os.WriteFile(filepath.Join(dir, "child-abcdefg.jsonl"), []byte(childJSONL), 0644)

	info := session.SessionInfo{Path: parentPath, ShortID: "parent-"}
	cfg := ui.Config{
		Width:       80,
		Height:      24,
		SessionInfo: info,
	}
	m := ui.NewModel(cfg)

	// Load parent messages
	f, _ := os.Open(parentPath)
	defer f.Close()
	msgs, _, _ := session.ParseAll(f)
	m.LoadMessages(msgs)

	// Build and set sub-agent index
	idx, err := session.BuildSubAgentIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.SetSubAgentIndex(idx)

	if !m.HasSubAgent("agent-tool-1") {
		t.Error("should detect sub-agent for agent-tool-1")
	}
	if m.HasSubAgent("nonexistent-id") {
		t.Error("should not detect sub-agent for nonexistent ID")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./ui/ -run TestModelSubAgentIndex -v`
Expected: FAIL — `ui.SetSubAgentIndex` and `ui.HasSubAgent` undefined

- [ ] **Step 3: Add subAgentIndex to Model**

In `ui/model.go`, add field to `Model` struct:

```go
// Sub-agent session index: parentToolUseID → session file path
subAgentIndex session.SubAgentIndex
```

Add methods:

```go
// SetSubAgentIndex sets the sub-agent session index for linking Agent tool_use
// blocks to their child sessions.
func (m *Model) SetSubAgentIndex(idx session.SubAgentIndex) {
	m.subAgentIndex = idx
}

// HasSubAgent reports whether a tool call ID has a linked sub-agent session.
func (m *Model) HasSubAgent(toolID string) bool {
	if m.subAgentIndex == nil {
		return false
	}
	_, ok := m.subAgentIndex[toolID]
	return ok
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./ui/ -run TestModelSubAgentIndex -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add ui/model.go ui/subagent_test.go
git commit -m "feat(ui): add subAgentIndex to Model with setter and lookup"
```

---

### Task 7: Lazy-load SubSession on toggleExpand

**Files:**
- Modify: `ui/model.go` (toggleExpand function)

- [ ] **Step 1: Write the failing test**

Append to `ui/subagent_test.go`:

```go
import (
	"encoding/json"
	"github.com/yuyamada/cctail/session"
)

func TestToggleExpandLoadsSubSession(t *testing.T) {
	dir := t.TempDir()

	// Create child session
	childJSONL := `{"parentToolUseID":"agent-tool-1","type":"user","uuid":"u2","timestamp":"2024-01-01T12:00:02Z","message":{"role":"user","content":"sub task"}}
{"type":"assistant","uuid":"a2","timestamp":"2024-01-01T12:00:03Z","message":{"role":"assistant","content":[{"type":"text","text":"sub result"}]}}
`
	childPath := filepath.Join(dir, "child-abcdefg.jsonl")
	os.WriteFile(childPath, []byte(childJSONL), 0644)

	// Build model with Agent ToolCall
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

	// Focus and expand
	m.SetFocusedID("agent-tool-1")
	m.ToggleExpandFocused()

	// Verify SubSession was populated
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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./ui/ -run TestToggleExpandLoadsSubSession -v`
Expected: FAIL — methods not defined

- [ ] **Step 3: Add sub-session loading to toggleExpand**

In `ui/model.go`, add helper methods:

```go
// SetFocusedID sets the currently focused block ID (exported for testing).
func (m *Model) SetFocusedID(id string) {
	m.focusedID = id
}

// ToggleExpandFocused toggles expansion of the currently focused block (exported for testing).
func (m *Model) ToggleExpandFocused() {
	m.toggleExpand(m.focusedID)
}

// FindToolCallInMessages searches all messages for a ToolCall with the given ID.
// Returns a pointer to the ToolCall, or nil if not found.
func (m *Model) FindToolCallInMessages(id string) *session.ToolCall {
	for mi := range m.messages {
		for bi := range m.messages[mi].Blocks {
			if tc, ok := m.messages[mi].Blocks[bi].(session.ToolCall); ok && tc.ID == id {
				return &tc
			}
		}
	}
	return nil
}
```

Modify `toggleExpand` to load sub-session. Add before the final brace of `toggleExpand`, after `m.expandedTools[id] = nowExpanded`:

```go
// Lazy-load sub-agent session on first expand of an Agent ToolCall.
if nowExpanded && m.subAgentIndex != nil {
	if childPath, ok := m.subAgentIndex[id]; ok {
		m.loadSubSession(id, childPath)
	}
}
```

Add the `loadSubSession` method:

```go
// loadSubSession parses a sub-agent session file and attaches it to the
// ToolCall with the given ID in m.messages.
func (m *Model) loadSubSession(toolID, path string) {
	// Find the ToolCall in messages and update in place.
	for mi := range m.messages {
		for bi := range m.messages[mi].Blocks {
			tc, ok := m.messages[mi].Blocks[bi].(session.ToolCall)
			if !ok || tc.ID != toolID || tc.SubSession != nil {
				continue
			}
			msgs, err := session.ParseAllFromPath(path)
			if err != nil {
				return
			}
			stem := filepath.Base(path)
			stem = strings.TrimSuffix(stem, ".jsonl")
			shortID := stem
			if len(stem) > 7 {
				shortID = stem[:7]
			}
			tc.SubSession = &session.SubSession{
				Path:     path,
				ShortID:  shortID,
				Messages: msgs,
			}
			m.messages[mi].Blocks[bi] = tc
			return
		}
	}
}
```

Add import `"path/filepath"` to `ui/model.go` if not present.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./ui/ -run TestToggleExpandLoadsSubSession -v`
Expected: PASS

- [ ] **Step 5: Run full test suite**

Run: `go test ./...`
Expected: All PASS

- [ ] **Step 6: Commit**

```bash
git add ui/model.go ui/subagent_test.go
git commit -m "feat(ui): lazy-load sub-agent session on Agent tool_use expand"
```

---

### Task 8: Pass Depth through renderMessageBlocks and wire Options

**Files:**
- Modify: `ui/model.go` (renderMessageBlocks)

- [ ] **Step 1: Write the failing test**

Append to `ui/subagent_test.go`:

```go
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

	// The viewport content should contain the sub-session text
	content := m.ViewportContent()
	if !strings.Contains(content, "sub result text") {
		t.Error("expanded viewport should contain sub-session text 'sub result text'")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./ui/ -run TestExpandedAgentShowsSubSessionContent -v`
Expected: FAIL — `ViewportContent` undefined or sub-session not rendered

- [ ] **Step 3: Wire Options.Depth in renderMessageBlocks and add ViewportContent**

Add `ViewportContent` to `ui/model.go`:

```go
// ViewportContent returns the current rendered content string (exported for testing).
func (m *Model) ViewportContent() string {
	return m.content
}
```

In `renderMessageBlocks`, update the `render.Options` passed to `render.Message` (or update how the ToolCall case renders) to include the sub-agent index awareness. The key change: in the ToolCall rendering block within `renderMessageBlocks`, pass `render.Options` with `Depth: 0` so the render layer handles sub-session rendering.

Replace the ToolCall rendering in `renderMessageBlocks` (around lines 1155-1194) to pass full `render.Options`:

```go
case session.ToolCall:
	if b.Name == "Skill" {
		break
	}
	expanded := m.expandedTools[b.ID]
	fullExpand := m.fullExpandTools[b.ID]

	// For Agent with SubSession, skip cache and use render.Message path
	if b.Name == "Agent" && b.SubSession != nil && expanded {
		opts := render.Options{
			Width:         m.width - 1,
			ExpandedTools: m.expandedTools,
			RootDir:       m.cfg.SessionInfo.RootDir(),
			Depth:         0,
		}
		rendered = render.Message(
			session.Message{UUID: msg.UUID, Role: msg.Role, Blocks: []session.Block{b}},
			opts,
		)
		if !strings.HasSuffix(rendered, "\n") {
			rendered += "\n"
		}
	} else {
		cacheKey := toolCacheKey(b, expanded, fullExpand, m.width)
		if cached, ok := m.toolRenderCache[cacheKey]; ok {
			rendered = cached
		} else {
			rootDir := m.cfg.SessionInfo.RootDir()
			if expanded {
				maxLines := expandedMaxLines
				if fullExpand {
					maxLines = 0
				}
				rendered = render.ToolExpanded(b, m.width-1, rootDir, maxLines) + "\n"
			} else {
				rendered = render.ToolCollapsedPreview(b, m.width-1, rootDir) + "\n"
			}
			m.toolRenderCache[cacheKey] = rendered
		}
	}
```

Note: You need to declare `var rendered string` before the switch and handle focus/padding after. Follow the existing pattern — the `rendered` variable is already used in the existing code structure.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./ui/ -run TestExpandedAgentShowsSubSessionContent -v`
Expected: PASS

- [ ] **Step 5: Run full test suite**

Run: `go test ./...`
Expected: All PASS

- [ ] **Step 6: Commit**

```bash
git add ui/model.go ui/subagent_test.go
git commit -m "feat(ui): pass Depth through render pipeline for sub-session display"
```

---

### Task 9: Wire index building into session load flow

**Files:**
- Modify: `main.go` or the session load path

- [ ] **Step 1: Find the session load call site**

Read `main.go` to find where sessions are loaded and `Model` is created.

- [ ] **Step 2: Add index building after session discovery**

After `session.Discover()` or `session.DiscoverInDir()` returns, build the sub-agent index from the same directory:

```go
idx, err := session.BuildSubAgentIndex(filepath.Dir(sessionInfo.Path))
if err != nil {
	// Non-fatal: sub-agent linking won't work but core functionality is unaffected
	fmt.Fprintf(os.Stderr, "cctail: build sub-agent index: %v\n", err)
	idx = session.SubAgentIndex{}
}
```

After `NewModel(cfg)`, call:

```go
m.SetSubAgentIndex(idx)
```

Also build and set the index when switching sessions (in the `[`/`]` and `s` key handler paths).

- [ ] **Step 3: Run the application and verify**

Run: `go build && ./cctail`
Open a session that has Agent tool_use blocks. Press `o` on one — verify the sub-session content appears inline with `│` border.

- [ ] **Step 4: Run full test suite**

Run: `go test ./...`
Expected: All PASS

- [ ] **Step 5: Commit**

```bash
git add main.go
git commit -m "feat: wire sub-agent index building into session load flow"
```

---

### Task 10: Add lineMap entries for sub-session blocks

**Files:**
- Modify: `ui/model.go` (renderMessageBlocks, blockOrder)

- [ ] **Step 1: Write the failing test**

Append to `ui/subagent_test.go`:

```go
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
	// Should contain the parent Agent ID and sub-session block IDs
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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./ui/ -run TestSubSessionBlocksInBlockOrder -v`
Expected: FAIL — `BlockOrder` undefined or no `sub:` prefixed IDs

- [ ] **Step 3: Add sub-session blocks to lineMap and blockOrder**

Export `blockOrder` for testing:

```go
func (m *Model) BlockOrder() []string {
	return m.blockOrder()
}
```

In `renderMessageBlocks`, when rendering an expanded Agent with SubSession, add lineMap entries for child blocks with prefixed IDs. When building the child's rendered content via `render.Message`, count the output lines and assign `sub:<shortID>:<childBlockID>` to lineMap entries.

In `blockOrder()`, when encountering an expanded Agent ToolCall with SubSession, recurse into the sub-session messages to include their block IDs with the `sub:` prefix.

```go
case session.ToolCall:
	if b.Name != "Skill" {
		id = b.ID
	}
	// Include sub-session blocks when expanded
	if b.Name == "Agent" && b.SubSession != nil && m.expandedTools[b.ID] {
		ids = append(ids, id)
		for _, subMsg := range b.SubSession.Messages {
			for subBI, subBlock := range subMsg.Blocks {
				var subID string
				switch sb := subBlock.(type) {
				case session.TextBlock:
					subID = fmt.Sprintf("sub:%s:%s-%d", b.SubSession.ShortID, subMsg.UUID, subBI)
				case session.ToolCall:
					subID = fmt.Sprintf("sub:%s:%s", b.SubSession.ShortID, sb.ID)
				case session.SkillBlock:
					subID = fmt.Sprintf("sub:%s:%s", b.SubSession.ShortID, sb.ID)
				}
				if subID != "" {
					ids = append(ids, subID)
				}
			}
		}
		id = "" // already added
	}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./ui/ -run TestSubSessionBlocksInBlockOrder -v`
Expected: PASS

- [ ] **Step 5: Run full test suite**

Run: `go test ./...`
Expected: All PASS

- [ ] **Step 6: Commit**

```bash
git add ui/model.go ui/subagent_test.go
git commit -m "feat(ui): include sub-session blocks in lineMap and blockOrder"
```

---

### Task 11: Integration test with real JSONL testdata

**Files:**
- Create: `session/testdata/parent_with_agent.jsonl`
- Create: `session/testdata/child_subagent.jsonl`
- Modify: `session/index_test.go`

- [ ] **Step 1: Create test JSONL files**

Create `session/testdata/parent_with_agent.jsonl`:

```json
{"type":"user","uuid":"u1","timestamp":"2024-01-01T12:00:00Z","message":{"role":"user","content":"Explore the codebase"}}
{"type":"assistant","uuid":"a1","timestamp":"2024-01-01T12:00:01Z","message":{"role":"assistant","content":[{"type":"text","text":"I'll explore the codebase."},{"type":"tool_use","id":"toolu_agent1","name":"Agent","input":{"description":"explore codebase","prompt":"find key files"}}]}}
{"type":"user","uuid":"u2","timestamp":"2024-01-01T12:00:10Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_agent1","content":"Found 5 key files."}]}}
```

Create `session/testdata/child_subagent.jsonl`:

```json
{"parentToolUseID":"toolu_agent1","type":"user","uuid":"sub-u1","timestamp":"2024-01-01T12:00:02Z","message":{"role":"user","content":"find key files"}}
{"type":"assistant","uuid":"sub-a1","timestamp":"2024-01-01T12:00:03Z","message":{"role":"assistant","content":[{"type":"text","text":"Searching..."},{"type":"tool_use","id":"sub-bash1","name":"Bash","input":{"command":"find . -name '*.go'"}}]}}
{"type":"user","uuid":"sub-u2","timestamp":"2024-01-01T12:00:04Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"sub-bash1","content":"./main.go\n./session/parser.go\n./ui/model.go"}]}}
{"type":"assistant","uuid":"sub-a2","timestamp":"2024-01-01T12:00:05Z","message":{"role":"assistant","content":[{"type":"text","text":"Found 3 key Go files."}]}}
```

- [ ] **Step 2: Write integration test**

Append to `session/index_test.go`:

```go
func TestBuildSubAgentIndexWithTestdata(t *testing.T) {
	// Copy testdata files to a temp dir to test index building
	dir := t.TempDir()

	parentData, err := os.ReadFile("testdata/parent_with_agent.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "parent-1234567.jsonl"), parentData, 0644)

	childData, err := os.ReadFile("testdata/child_subagent.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "child-abcdefg.jsonl"), childData, 0644)

	idx, err := session.BuildSubAgentIndex(dir)
	if err != nil {
		t.Fatal(err)
	}

	childPath, ok := idx["toolu_agent1"]
	if !ok {
		t.Fatal("index should contain toolu_agent1")
	}

	// Parse the child session
	msgs, err := session.ParseAllFromPath(childPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 3 {
		t.Fatalf("want 3 messages in child session, got %d", len(msgs))
	}

	// Verify the child has a Bash tool call with result
	assistantMsg := msgs[1]
	if len(assistantMsg.Blocks) < 2 {
		t.Fatalf("want >= 2 blocks in assistant message, got %d", len(assistantMsg.Blocks))
	}
	tc, ok := assistantMsg.Blocks[1].(session.ToolCall)
	if !ok {
		t.Fatal("block[1] should be ToolCall")
	}
	if tc.Name != "Bash" {
		t.Errorf("tool name: want Bash, got %s", tc.Name)
	}
	if tc.Result == nil || !strings.Contains(tc.Result.Content, "main.go") {
		t.Error("Bash result should contain main.go")
	}
}
```

- [ ] **Step 3: Run test to verify it passes**

Run: `go test ./session/ -run TestBuildSubAgentIndexWithTestdata -v`
Expected: PASS

- [ ] **Step 4: Commit**

```bash
git add session/testdata/parent_with_agent.jsonl session/testdata/child_subagent.jsonl session/index_test.go
git commit -m "test: add integration test with real JSONL testdata for sub-agent linking"
```

---

### Task 12: Final verification

- [ ] **Step 1: Run full test suite**

Run: `go test ./... -v`
Expected: All PASS

- [ ] **Step 2: Build and manual test**

Run: `go build && ./cctail`

Verify:
1. Open a session with Agent tool_use blocks
2. Agent blocks show `[sub-session: <shortID>]` indicator when linked
3. Press `o` to expand — sub-session messages appear inline with `│` border
4. Press `o` again — sub-session collapses
5. `J`/`K` navigation works through sub-session blocks
6. `C` collapses everything including sub-sessions
7. Nested sub-agents (Agent within Agent) work recursively

- [ ] **Step 3: Commit any final fixes**

```bash
git add -A
git commit -m "feat: complete sub-agent session linking (closes #105)"
```
