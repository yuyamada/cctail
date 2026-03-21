# cctail Design Spec

**Date:** 2026-03-21
**Status:** Approved

## Problem

Claude Code displays conversation history and the prompt input at the bottom of a single terminal pane. When reviewing past output while composing the next prompt, users must repeatedly scroll up and down — a context-switching cost that interrupts flow.

## Solution

`cctail` is a TUI tool that runs in a separate tmux pane alongside Claude Code. It reads Claude Code's JSONL transcript files and renders the full conversation history in a scrollable, keyboard-navigable view with real-time tail-following.

---

## Architecture

```
cctail/
├── main.go              # Entry point, CLI argument parsing
├── session/
│   ├── discover.go      # Session discovery from ~/.claude/projects/
│   ├── parser.go        # JSONL → Go structs, ToolUse/ToolResult pairing
│   └── watcher.go       # fsnotify-based file tail with polling fallback
├── ui/
│   ├── model.go         # Bubble Tea Model / Update / View
│   ├── keymap.go        # Key binding definitions
│   └── picker.go        # Interactive session picker
└── render/
    ├── message.go       # user/assistant message rendering
    └── tool.go          # tool_use / tool_result collapsible rendering
```

### Data flow

```
~/.claude/projects/<encoded-project>/<session-id>.jsonl
        │
        ├── [startup]   parser.go reads all lines, pairs ToolUse+ToolResult
        └── [on append] watcher.go detects new lines → sends tea.Msg to UI
                        parser.go updates existing ToolCall if a new ToolResult
                        arrives for an already-seen ToolUse ID
```

`session/` and `render/` packages are UI-independent and testable in isolation.

### Technology Stack

- **Language:** Go
- **TUI framework:** Bubble Tea (bubbletea + bubbles + lipgloss)
- **File watching:** fsnotify with polling fallback
- **Rationale:** Go produces a single distributable binary with fast startup. Bubble Tea's `viewport` component provides first-class scrolling. lipgloss enables Claude Code-adjacent visual styling without a browser runtime.

---

## Session Detection

### Path encoding algorithm

Claude Code encodes the working directory path to a directory name by:
1. Replacing every `/` with `-`
2. Stripping the leading `-` that results from step 1 on an absolute path

Example: `/Users/yuyamada/workspace/myapp` → `-Users-yuyamada-workspace-myapp`

This must be reproduced exactly in `discover.go` using `strings.ReplaceAll(path, "/", "-")` (no percent-encoding).

### Selection logic

1. **Explicit argument:** `cctail <path-or-session-id>` — use directly
2. **Auto-detection:**
   a. Apply encoding algorithm to `os.Getwd()` to derive the project key
   b. List `*.jsonl` files under `~/.claude/projects/<encoded>/`
   c. If exactly one file → select automatically
   d. If multiple files → show interactive picker sorted by modification time (newest first)
   e. If zero files → print error and exit

### Session picker UI

The picker appears when multiple JSONL files exist for the current project. It uses the `bubbles/list` component:

```
┌──────────────────────────────────────────────────────┐
│ cctail — select a session                            │
├──────────────────────────────────────────────────────┤
│                                                      │
│  > a1b2c3f  2026-03-21 14:32  (active, 42 messages) │  <- most recent, highlighted
│    d4e5f6a  2026-03-21 11:10  (28 messages)          │
│    7890abc  2026-03-20 09:05  (15 messages)          │
│                                                      │
├──────────────────────────────────────────────────────┤
│  j/k:navigate  Enter:select  q:quit                  │
└──────────────────────────────────────────────────────┘
```

Each row shows: short session ID (first 7 chars of filename stem), last-modified timestamp, and message count. A session is labeled `(active)` if its file was modified within the last 5 minutes.

---

## Data Model

### JSONL format

Claude Code JSONL entries take this shape:

```json
{
  "type": "user" | "assistant",
  "uuid": "...",
  "timestamp": "2024-01-01T12:34:01Z",
  "message": {
    "role": "user" | "assistant",
    "content": "string" | [
      { "type": "text", "text": "..." },
      { "type": "tool_use", "id": "...", "name": "Read", "input": {} },
      { "type": "tool_result", "tool_use_id": "...", "content": "..." }
    ]
  }
}
```

**Authoritative role source:** use the outer `type` field. `message.role` is ignored because `type: "user"` entries can contain `tool_result` content blocks (Claude Code emits these), which would create ambiguity if `message.role` were used.

### Go types

```go
type Role int
const (RoleUser Role = iota; RoleAssistant)

// Message is the top-level unit rendered in the viewport.
type Message struct {
    UUID      string
    Timestamp time.Time
    Role      Role
    Blocks    []Block
}

type Block interface{ blockType() string }

type TextBlock struct {
    Text string
}

// ToolCall pairs a ToolUse with its (possibly pending) ToolResult.
// This pairing happens in parser.go, not in the UI layer.
type ToolCall struct {
    ID       string
    Name     string
    Input    json.RawMessage
    Result   *ToolResult  // nil while in-flight
    Expanded bool         // UI state: whether output is shown
}

type ToolResult struct {
    Content string
    IsError bool
}
```

### ToolUse / ToolResult pairing

Pairing happens in `parser.go`. The parser maintains a `map[string]*ToolCall` keyed by `tool_use_id`. When a `tool_result` block is seen, the parser looks up the matching `ToolCall` and sets its `Result` field. The UI model receives the updated `ToolCall` via a `tea.Msg`.

**In-flight state:** When a `ToolUse` has been parsed but no matching `ToolResult` has arrived yet, `Result` is `nil`. The renderer displays:

```
⟳ Bash  go test ./...
```

Once the result arrives:
- Exit 0 or no error → `▶ Bash  go test ./...    [ok]`
- Error result       → `▶ Bash  go test ./...    [err]` (rendered in red)

---

## UI Layout

### Main view

```
┌──────────────────────────────────────────────────────┐
│ cctail  │  session: a1b2c3  │  myapp  │  [FOLLOW]    │  <- header
├──────────────────────────────────────────────────────┤
│                                                      │
│ ● User  12:34:01                                     │
│ Please help me refactor this function...             │
│                                                      │
│ ● Assistant  12:34:05                                │
│ Sure! Let me read the file first.                    │
│   ▶ Read  src/foo.go                        [ok]     │  <- collapsed
│   ▼ Bash  go test ./...                    [ok]      │  <- expanded (focused)
│   ┌──────────────────────────────────────────┐      │
│   │ ok  github.com/user/myapp/...            │      │
│   │ PASS                                     │      │
│   └──────────────────────────────────────────┘      │
│ Tests pass. Here's the refactored version:           │
│                                                      │
├──────────────────────────────────────────────────────┤
│  j/k:scroll  Tab:next tool  Enter:expand  f:follow  q│  <- footer
└──────────────────────────────────────────────────────┘
```

### Cursor and focus model

There are two independent navigation concepts:

1. **Scroll offset** (`j`/`k`, `↑`/`↓`) — moves the viewport up/down by one line, identical to a standard pager.
2. **Tool call focus** (`Tab` / `Shift+Tab`) — cycles the focused `ToolCall` among all visible tool calls. The focused tool call is highlighted with a different background color. `Enter` toggles `Expanded` on the focused tool call.

Focus is independent of scroll: focusing a tool call does not move the viewport, but `Enter` on an expanded tool call scrolls the viewport to show the output if it would otherwise be clipped.

When no tool call is focused (e.g., at startup), `Tab` focuses the first visible tool call and `Enter` is a no-op.

### Key Bindings

| Key | Action |
|-----|--------|
| `j` / `↓` | Scroll down one line |
| `k` / `↑` | Scroll up one line |
| `g` | Jump to top |
| `G` | Jump to bottom |
| `Tab` | Focus next tool call |
| `Shift+Tab` | Focus previous tool call |
| `Enter` | Expand / collapse focused tool call |
| `f` | Toggle follow mode |
| `s` | Open session picker |
| `q` | Quit |

### Follow Mode

Follow mode is **on by default**. It disables automatically when the user presses `k` or `↑`. Re-enable with `f` or `G`.

---

## Tool Call Rendering

Tool calls default to a single collapsed line showing tool name and status:

```
▶ Bash  go test ./...    [ok]    <- collapsed, not focused
▶ Read  src/foo.go       [ok]    <- collapsed, focused (highlighted bg)
⟳ Edit  src/bar.go               <- in-flight (no result yet)
```

`Enter` on the focused tool call expands it inline:

```
▼ Bash  go test ./...    [ok]
┌─────────────────────────────────┐
│ ok  github.com/user/myapp/pkg   │
│ PASS                            │
└─────────────────────────────────┘
```

---

## Error Handling

| Scenario | Behavior |
|----------|----------|
| `~/.claude/projects/` missing | Print error and exit |
| JSONL file deleted mid-session | Show `[file removed]` in header; retain already-read messages |
| Malformed JSONL line | Skip line silently; log to stderr with line number |
| fsnotify fails (permission error, inotify limit, network fs) | Fall back to polling the file size every 1 second; show `[polling]` in header |
| fsnotify polling: new session file created | Poll the directory listing every 5 seconds to detect new files |
| Terminal width < 40 columns | Minimal mode: show only `Role  HH:MM` header per message and first 1 line of text; tool calls show as `• ToolName` with no status badge |

### Minimal rendering mode (width < 40)

```
● User 12:34
Please help me...

● Assistant 12:34
Sure! Let me...
• Read
• Bash
Tests pass.
```

---

## Testing Strategy

- **`session/parser.go`** — fixture JSONL files cover all block types including in-flight tool calls (ToolUse with no matching ToolResult); parse output compared to expected structs
- **`session/watcher.go`** — write lines to a tmpfile; assert events arrive within timeout; test polling fallback by simulating fsnotify failure
- **`session/discover.go`** — create temp directory tree with multiple JSONL files; verify path encoding and detection logic
- **`render/`** — snapshot tests compare rendered strings for each block type including in-flight, collapsed, and expanded states
- **UI (`ui/model.go`)** — `teatest` package validates Update logic: key events, follow mode toggle, expand/collapse, Tab focus cycling, scroll-to-show on expand
