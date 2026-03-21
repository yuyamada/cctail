# UI Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Redesign cctail's UI to match Claude Code's visual style, fix viewport drift on tool expand/collapse, and add mouse click to toggle tool calls.

**Architecture:** Three sequential tasks. Tasks 1 and 2 update the render package (tool.go and message.go). Task 3 updates the UI model (model.go) to render blocks directly (bypassing render.Message), build a line→toolcall map for mouse support, and fix viewport drift.

**Tech Stack:** Go, Bubble Tea (bubbletea + bubbles/viewport), lipgloss

---

## Codebase Context

Key files (read before implementing):
- `render/tool.go` — renders individual tool calls; exports `ToolLine` and `ToolExpanded`
- `render/message.go` — renders messages; exports `Message(msg, opts)` and `Options` struct
- `render/message_test.go` — existing tests; some will need updating
- `ui/model.go` — Bubble Tea model; `refreshViewport()` calls `render.Message` per message
- `main.go` — creates `tea.NewProgram`

**Current `ToolLine` signature:** `ToolLine(tc session.ToolCall, focused bool, width int) string`
**Current `render.Options`:** has `FocusedTool string` field

Run `go test ./...` to verify baseline before starting.

---

## Task 1: Tool Call Renderer Redesign

**Files:**
- Modify: `render/tool.go`
- Create: `render/tool_test.go`

### What changes
- Remove `focused bool` param from `ToolLine`
- Replace `▶`/`⟳` icons + `[ok]`/`[err]` badges with `⏺` colored by status
- Replace rounded-border box in `ToolExpanded` with `│ `-prefixed lines
- Add `extractArgs(input json.RawMessage) string` for argument extraction
- Remove `truncateName`, `indentBlock`, `styleBox`, `styleFocused`, `styleBullet` (unused after this)

### New styles needed

```go
var (
    styleBulletOk      = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
    styleBulletErr     = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
    styleBulletPending = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
    styleToolName      = lipgloss.NewStyle().Bold(true)
    styleDim           = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)
```

### extractArgs implementation

```go
import (
    "encoding/json"
    "sort"
    "strings"
)

func extractArgs(input json.RawMessage) string {
    if len(input) == 0 {
        return ""
    }
    var m map[string]json.RawMessage
    if err := json.Unmarshal(input, &m); err != nil {
        return ""
    }

    getString := func(key string) (string, bool) {
        v, ok := m[key]
        if !ok {
            return "", false
        }
        var s string
        if err := json.Unmarshal(v, &s); err != nil {
            return "", false
        }
        return s, true
    }

    trunc := func(s string, n int) string {
        if len([]rune(s)) <= n {
            return s
        }
        return string([]rune(s)[:n-1]) + "…"
    }

    if v, ok := getString("file_path"); ok {
        return trunc(v, 60)
    }
    if v, ok := getString("command"); ok {
        return trunc(v, 60)
    }
    if v, ok := getString("pattern"); ok {
        arg := trunc(v, 40)
        if p, ok := getString("path"); ok {
            suffix := " in " + p
            if len([]rune(arg+suffix)) > 60 {
                suffix = " in " + trunc(p, 60-len([]rune(arg))-4)
            }
            arg += suffix
        }
        return arg
    }
    if v, ok := getString("query"); ok {
        return trunc(v, 60)
    }

    // Fallback: sort keys alphabetically, take first string value
    keys := make([]string, 0, len(m))
    for k := range m {
        keys = append(keys, k)
    }
    sort.Strings(keys)
    for _, k := range keys {
        if v, ok := getString(k); ok {
            return trunc(v, 60)
        }
    }
    return ""
}
```

### New ToolLine

```go
// ToolLine renders a single collapsed (or in-flight) tool call line.
func ToolLine(tc session.ToolCall, width int) string {
    var bullet string
    if tc.Result == nil {
        bullet = styleBulletPending.Render("⏺")
    } else if tc.Result.IsError {
        bullet = styleBulletErr.Render("⏺")
    } else {
        bullet = styleBulletOk.Render("⏺")
    }

    args := extractArgs(tc.Input)
    name := styleToolName.Render(tc.Name)
    argsStr := styleDim.Render("(" + args + ")")
    return bullet + " " + name + argsStr
}
```

### New ToolExpanded

```go
// ToolExpanded renders the tool call header plus │-prefixed output lines.
func ToolExpanded(tc session.ToolCall, width int) string {
    header := ToolLine(tc, width)
    if tc.Result == nil {
        return header
    }
    content := strings.TrimRight(tc.Result.Content, "\n")
    var sb strings.Builder
    sb.WriteString(header)
    for _, line := range strings.Split(content, "\n") {
        sb.WriteString("\n")
        sb.WriteString(styleDim.Render("│ ") + line)
    }
    return sb.String()
}
```

### Steps

- [ ] **Step 1: Write failing tests for `extractArgs`**

Create `render/tool_test.go`:

```go
package render

import (
    "encoding/json"
    "strings"
    "testing"

    "github.com/yuyamada/cctail/session"
)

func TestExtractArgs_FilePath(t *testing.T) {
    input := json.RawMessage(`{"file_path": "path/to/file.go"}`)
    got := extractArgs(input)
    if got != "path/to/file.go" {
        t.Errorf("got %q", got)
    }
}

func TestExtractArgs_Command(t *testing.T) {
    input := json.RawMessage(`{"command": "go test ./..."}`)
    got := extractArgs(input)
    if got != "go test ./..." {
        t.Errorf("got %q", got)
    }
}

func TestExtractArgs_Pattern(t *testing.T) {
    input := json.RawMessage(`{"pattern": "func.*Error", "path": "session/"}`)
    got := extractArgs(input)
    if got != "func.*Error in session/" {
        t.Errorf("got %q", got)
    }
}

func TestExtractArgs_FallbackAlphabetical(t *testing.T) {
    // "alpha" comes before "beta" alphabetically
    input := json.RawMessage(`{"beta": "b-value", "alpha": "a-value"}`)
    got := extractArgs(input)
    if got != "a-value" {
        t.Errorf("got %q, want a-value", got)
    }
}

func TestExtractArgs_Truncation(t *testing.T) {
    long := strings.Repeat("x", 65) // 65 chars, exceeds 60-char limit
    input := json.RawMessage(`{"file_path": "` + long + `"}`)
    got := extractArgs(input)
    if len([]rune(got)) != 60 {
        t.Errorf("got len %d, want 60", len([]rune(got)))
    }
    if !strings.HasSuffix(got, "…") {
        t.Errorf("got %q, want trailing …", got)
    }
}

func TestExtractArgs_Empty(t *testing.T) {
    got := extractArgs(json.RawMessage(`{}`))
    if got != "" {
        t.Errorf("got %q, want empty", got)
    }
}

func TestToolLine_Pending(t *testing.T) {
    tc := session.ToolCall{ID: "1", Name: "Read", Input: json.RawMessage(`{"file_path":"foo.go"}`)}
    line := ToolLine(tc, 80)
    if !strings.Contains(line, "Read") {
        t.Error("missing tool name")
    }
    if !strings.Contains(line, "foo.go") {
        t.Error("missing arg")
    }
}

func TestToolLine_Success(t *testing.T) {
    tc := session.ToolCall{
        ID: "1", Name: "Read",
        Input:  json.RawMessage(`{"file_path":"foo.go"}`),
        Result: &session.ToolResult{Content: "ok", IsError: false},
    }
    line := ToolLine(tc, 80)
    if !strings.Contains(line, "Read") {
        t.Error("missing tool name")
    }
}

func TestToolExpanded_ShowsOutput(t *testing.T) {
    tc := session.ToolCall{
        ID: "1", Name: "Read",
        Input:  json.RawMessage(`{"file_path":"foo.go"}`),
        Result: &session.ToolResult{Content: "line1\nline2", IsError: false},
    }
    out := ToolExpanded(tc, 80)
    if !strings.Contains(out, "│") {
        t.Error("missing │ prefix")
    }
    if !strings.Contains(out, "line1") || !strings.Contains(out, "line2") {
        t.Error("missing output content")
    }
}
```

Note: add `"strings"` and `"github.com/yuyamada/cctail/session"` to imports.

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./render/ -run TestExtract -v
```
Expected: compile error (functions don't exist yet)

- [ ] **Step 3: Implement `extractArgs`, new `ToolLine`, new `ToolExpanded` in `render/tool.go`**

Replace the entire file with the new implementation. Keep the package declaration and imports. Remove `truncateName`, `indentBlock`, `styleBox`, `styleFocused`, `styleBullet`, `styleOk`, `styleErr`, `styleSpinner`. Add `styleBulletOk`, `styleBulletErr`, `styleBulletPending`, `styleToolName`, `styleDim`.

- [ ] **Step 4: Run tests**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./render/ -v
```
Expected: PASS (tool_test.go passes; message_test.go may have compile errors from `focused bool` param — fix those too by removing the `focused` argument from any `ToolLine` calls in message_test.go)

- [ ] **Step 5: Commit**

```bash
git add render/tool.go render/tool_test.go && git commit -m "feat: redesign tool call renderer with Claude Code style"
```

---

## Task 2: Message Renderer Redesign

**Files:**
- Modify: `render/message.go`
- Modify: `render/message_test.go` (update/remove obsolete tests)

### What changes
- Remove `FocusedTool string` from `Options`
- Remove all message header rendering (no role, no timestamp)
- Add exported `UserText(text string, width int) string` function
- Update `Message()` to: no header, `UserText` for user role, plain text for assistant, blank line between messages
- Update `ToolLine` call (remove `focused` arg)

### New `Options`

```go
type Options struct {
    Width         int
    Minimal       bool
    ExpandedTools map[string]bool
}
```

### New `UserText` function

```go
// UserText renders a user text block with ❯ prefix and gray background.
func UserText(text string, width int) string {
    lines := strings.Split(text, "\n")
    for i, line := range lines {
        if i == 0 {
            lines[i] = "❯ " + line
        } else {
            lines[i] = "  " + line
        }
    }
    joined := strings.Join(lines, "\n")
    style := lipgloss.NewStyle().Background(lipgloss.Color("237"))
    if width > 0 {
        style = style.Width(width)
    }
    return style.Render(joined)
}
```

### New `Message` function

```go
func Message(msg session.Message, opts Options) string {
    var sb strings.Builder

    for _, block := range msg.Blocks {
        switch b := block.(type) {
        case session.TextBlock:
            if msg.Role == session.RoleUser {
                sb.WriteString(UserText(b.Text, opts.Width))
                sb.WriteString("\n")
            } else {
                sb.WriteString(b.Text)
                sb.WriteString("\n")
            }
        case session.ToolCall:
            if opts.ExpandedTools[b.ID] {
                sb.WriteString(ToolExpanded(b, opts.Width))
            } else {
                sb.WriteString(ToolLine(b, opts.Width))
            }
            sb.WriteString("\n")
        }
    }

    return sb.String()
}
```

Note: blank line *between* messages is added by the caller (`refreshViewport`), not inside `Message()`.

### Steps

- [ ] **Step 1: Update `render/message_test.go`**

Remove tests that check for:
- Message headers (role, timestamp, `●` bullet)
- `FocusedTool` in `Options`
- The `focused` argument to `ToolLine`

Add new tests:

```go
func TestUserText_SingleLine(t *testing.T) {
    out := UserText("hello world", 0)
    if !strings.Contains(out, "❯ hello world") {
        t.Errorf("got %q", out)
    }
}

func TestUserText_MultiLine(t *testing.T) {
    out := UserText("line1\nline2", 0)
    if !strings.Contains(out, "❯ line1") {
        t.Error("missing ❯ prefix on first line")
    }
    if !strings.Contains(out, "  line2") {
        t.Error("missing indented second line")
    }
}

func TestMessage_AssistantText(t *testing.T) {
    msg := session.Message{
        Role: session.RoleAssistant,
        Blocks: []session.Block{session.TextBlock{Text: "hello"}},
    }
    out := Message(msg, Options{Width: 80})
    if !strings.Contains(out, "hello") {
        t.Errorf("got %q", out)
    }
    // No role header
    if strings.Contains(out, "assistant") || strings.Contains(out, "●") {
        t.Errorf("unexpected header in %q", out)
    }
}

func TestMessage_UserText(t *testing.T) {
    msg := session.Message{
        Role: session.RoleUser,
        Blocks: []session.Block{session.TextBlock{Text: "hi"}},
    }
    out := Message(msg, Options{Width: 80})
    if !strings.Contains(out, "❯") {
        t.Errorf("got %q, want ❯ prefix", out)
    }
}

func TestMessage_ToolCallCollapsed(t *testing.T) {
    tc := session.ToolCall{
        ID: "abc", Name: "Read",
        Input:  json.RawMessage(`{"file_path":"main.go"}`),
        Result: &session.ToolResult{Content: "content", IsError: false},
    }
    msg := session.Message{
        Role:   session.RoleAssistant,
        Blocks: []session.Block{tc},
    }
    out := Message(msg, Options{Width: 80})
    if !strings.Contains(out, "⏺") {
        t.Errorf("got %q, want ⏺", out)
    }
    if !strings.Contains(out, "Read") {
        t.Error("missing tool name")
    }
    if !strings.Contains(out, "main.go") {
        t.Error("missing arg")
    }
}

func TestMessage_ToolCallExpanded(t *testing.T) {
    tc := session.ToolCall{
        ID: "abc", Name: "Read",
        Input:  json.RawMessage(`{"file_path":"main.go"}`),
        Result: &session.ToolResult{Content: "file content", IsError: false},
    }
    msg := session.Message{
        Role:   session.RoleAssistant,
        Blocks: []session.Block{tc},
    }
    out := Message(msg, Options{Width: 80, ExpandedTools: map[string]bool{"abc": true}})
    if !strings.Contains(out, "│") {
        t.Errorf("got %q, want │ prefix on output", out)
    }
    if !strings.Contains(out, "file content") {
        t.Error("missing output content")
    }
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./render/ -v
```
Expected: compile errors or test failures (functions not updated yet)

- [ ] **Step 3: Implement changes in `render/message.go`**

- Remove `FocusedTool` from `Options`
- Remove `styleUserHeader`, `styleAssistantHeader`, `styleBullet` vars
- Remove minimal-mode rendering block
- Add `UserText()` function
- Rewrite `Message()` as shown above

- [ ] **Step 4: Run all tests**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./render/ -v
```
Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add render/message.go render/message_test.go && git commit -m "feat: redesign message renderer with Claude Code style"
```

---

## Task 3: Model Refactor — lineMap, Mouse, Drift Fix

**Files:**
- Modify: `ui/model.go`
- Modify: `ui/model_test.go` (update for removed focus fields)
- Modify: `main.go`

### What changes in `ui/model.go`

**Remove:**
- `focusedIdx int` field
- `toolIndex []toolRef` field and `toolRef` type
- `focusNext(dir int)` method
- `FocusedToolID() string` method
- `IsToolExpanded(id string) bool` method
- Tab / Shift+Tab key handling in `Update()`
- `FocusedTool` from `render.Options` in `refreshViewport()`

**Add:**
- `lineMap []string` field (index = content line, value = toolcall ID or "")

**Rewrite `refreshViewport()`** to render blocks directly (not via `render.Message`) so it can build `lineMap` simultaneously:

```go
func (m *Model) refreshViewport() {
    var sb strings.Builder
    var lineMap []string

    addLines := func(rendered string, toolID string) {
        sb.WriteString(rendered)
        n := strings.Count(rendered, "\n")
        for i := 0; i < n; i++ {
            lineMap = append(lineMap, toolID)
        }
    }

    for msgIdx, msg := range m.messages {
        if msgIdx > 0 {
            addLines("\n", "")
        }
        for _, block := range msg.Blocks {
            switch b := block.(type) {
            case session.TextBlock:
                if msg.Role == session.RoleUser {
                    addLines(render.UserText(b.Text, m.width)+"\n", "")
                } else {
                    addLines(b.Text+"\n", "")
                }
            case session.ToolCall:
                var rendered string
                if m.expandedTools[b.ID] {
                    rendered = render.ToolExpanded(b, m.width) + "\n"
                } else {
                    rendered = render.ToolLine(b, m.width) + "\n"
                }
                addLines(rendered, b.ID)
            }
        }
    }

    m.lineMap = lineMap
    m.viewport.SetContent(sb.String())
}
```

**Rewrite `toggleExpand()`:**

```go
func (m *Model) toggleExpand(id string) {
    if id == "" {
        return
    }
    savedOffset := m.viewport.YOffset
    m.expandedTools[id] = !m.expandedTools[id]
    m.refreshViewport()
    m.viewport.SetYOffset(savedOffset)

    if m.followMode {
        m.viewport.GotoBottom()
        return
    }

    // Find first line of this tool call in lineMap
    toolFirstLine := -1
    for i, v := range m.lineMap {
        if v == id {
            toolFirstLine = i
            break
        }
    }
    if toolFirstLine >= 0 && toolFirstLine >= savedOffset+m.viewport.Height {
        m.viewport.SetYOffset(toolFirstLine)
    }
}
```

**Add mouse handling to `Update()`:**

```go
case tea.MouseMsg:
    if msg.Type == tea.MouseLeft {
        absLine := m.viewport.YOffset + msg.Y - 1 // -1 for header row
        if absLine >= 0 && absLine < len(m.lineMap) {
            m.toggleExpand(m.lineMap[absLine])
        }
    }
```

**Update `Enter` key handling** (still works for keyboard-based expand without focus):

Since we removed focus/tab navigation, `Enter` no longer has a target. Remove the Enter key binding or repurpose it. Per spec, just remove it (mouse click is the primary way to expand).

**Update `renderFooter()`:**

```go
func (m Model) renderFooter() string {
    return lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Render(
        "  j/k:scroll  click:expand  f:follow  s:session  q:quit",
    )
}
```

**Update `AddMessage()`** — remove toolIndex building:

```go
func (m *Model) AddMessage(msg session.Message) {
    m.messages = append(m.messages, msg)
    m.refreshViewport()
}
```

### What changes in `main.go`

Verify that `tea.WithMouseCellMotion()` is already present. If not, add it:

```go
p := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion())
```

### Steps

- [ ] **Step 1: Update `ui/model_test.go`**

Remove any tests that reference `focusedIdx`, `FocusedToolID`, `IsToolExpanded`, `toolIndex`, or Tab key events. If the test file uses `FocusedTool` in `render.Options`, remove those usages.

- [ ] **Step 2: Run existing tests to see what breaks**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./ui/ -v
```
Expected: compile errors from removed fields/methods

- [ ] **Step 3: Implement all changes in `ui/model.go`**

Apply all removals and additions as specified above. Key checklist:
- Remove `toolRef` type and `toolIndex []toolRef` field
- Remove `focusedIdx int` field (and `focusedIdx: -1` in `NewModel`)
- Remove `focusNext`, `FocusedToolID`, `IsToolExpanded` methods
- Remove Tab/Shift+Tab from `Update()`
- Remove Enter key handling (or keep as no-op)
- Add `lineMap []string` to Model struct
- Rewrite `refreshViewport()` as shown
- Add `toggleExpand(id string)` method
- Add `tea.MouseMsg` case in `Update()`
- Update `AddMessage()` to remove toolIndex building
- Update `renderFooter()`
- Remove `FocusedTool` from `render.Options{}` in the old code path (now unused since refreshViewport does block-level rendering)

- [ ] **Step 4: Check `main.go` for `WithMouseCellMotion`**

```bash
grep -n "MouseCellMotion\|NewProgram" /Users/yuyamada/workspace/cctail/main.go
```

If not present, add `tea.WithMouseCellMotion()` to the `tea.NewProgram(...)` call.

- [ ] **Step 5: Build**

```bash
cd /Users/yuyamada/workspace/cctail && go build ./...
```
Expected: no errors

- [ ] **Step 6: Run all tests**

```bash
cd /Users/yuyamada/workspace/cctail && go test ./... -v
```
Expected: all PASS

- [ ] **Step 7: Smoke test**

```bash
cd /Users/yuyamada/workspace/cctail && go run . 2>/dev/null
```

Navigate to a session. Verify:
- No role headers / timestamps visible
- User messages have gray background with `❯` prefix
- Tool calls show `⏺ Name(args)` in color
- Clicking a tool call toggles its expanded state
- Expanding/collapsing does not drift the viewport position

- [ ] **Step 8: Install and commit**

```bash
cd /Users/yuyamada/workspace/cctail && go install . && git add ui/model.go ui/model_test.go main.go && git commit -m "feat: add mouse toggle, fix viewport drift, remove focus navigation"
```
