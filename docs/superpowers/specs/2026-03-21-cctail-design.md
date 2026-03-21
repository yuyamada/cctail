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
│   ├── parser.go        # JSONL → Go structs
│   └── watcher.go       # fsnotify-based file tail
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
        ├── [startup]  parser.go reads all lines
        └── [on append] watcher.go detects new lines → sends tea.Msg to UI
```

`session/` and `render/` packages are UI-independent and testable in isolation.

### Technology Stack

- **Language:** Go
- **TUI framework:** Bubble Tea (bubbletea + bubbles + lipgloss)
- **File watching:** fsnotify
- **Rationale:** Go produces a single distributable binary with fast startup. Bubble Tea's `viewport` component provides first-class scrolling. lipgloss enables Claude Code-adjacent visual styling without a browser runtime.

---

## Session Detection

1. **Explicit argument:** `cctail <path-or-session-id>` — use directly
2. **Auto-detection:**
   a. URL-encode the current working directory to derive the project path
      (e.g. `/Users/yuyamada/workspace/myapp` → `-Users-yuyamada-workspace-myapp`)
   b. List `*.jsonl` files under `~/.claude/projects/<encoded>/`
   c. If exactly one file → select automatically
   d. If multiple files → show interactive picker sorted by modification time

---

## Data Model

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

Go types:

```go
type Message struct {
    UUID      string
    Timestamp time.Time
    Role      Role   // RoleUser | RoleAssistant
    Blocks    []Block
}

type Block interface{ blockType() string }
type TextBlock  struct{ Text string }
type ToolUse    struct{ ID string; Name string; Input json.RawMessage; Expanded bool }
type ToolResult struct{ ToolUseID string; Content string; IsError bool }
```

---

## UI Layout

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
│   ▼ Bash  go test ./...                    [ok]      │  <- expanded
│   ┌──────────────────────────────────────────┐      │
│   │ ok  github.com/user/myapp/...            │      │
│   │ PASS                                     │      │
│   └──────────────────────────────────────────┘      │
│ Tests pass. Here's the refactored version:           │
│                                                      │
├──────────────────────────────────────────────────────┤
│  j/k:scroll  Enter:expand  f:follow  s:session  q:quit│  <- footer
└──────────────────────────────────────────────────────┘
```

### Key Bindings

| Key | Action |
|-----|--------|
| `j` / `↓` | Scroll down |
| `k` / `↑` | Scroll up |
| `g` | Jump to top |
| `G` | Jump to bottom |
| `Enter` | Expand / collapse tool call under cursor |
| `f` | Toggle follow mode |
| `s` | Open session picker |
| `q` | Quit |

### Follow Mode

Follow mode is **on by default**. It disables automatically when the user scrolls up (matching `tail -f` behavior). Re-enable with `f` or `G`.

---

## Tool Call Rendering

Tool calls default to a single collapsed line showing tool name and status:

```
▶ Bash  go test ./...    [ok]
▶ Read  src/foo.go       [ok]
▶ Edit  src/bar.go       [ok]
```

`Enter` expands inline to show full input/output:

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
| JSONL file deleted mid-session | Show warning in header; retain already-read messages |
| Malformed JSONL line | Skip line silently; log to stderr |
| fsnotify permission error | Fall back to 1-second polling |
| Terminal width < 40 columns | Switch to minimal text rendering |

---

## Testing Strategy

- **`session/parser.go`** — fixture JSONL files cover all block types; parse output compared to expected structs
- **`session/watcher.go`** — write lines to a tmpfile; assert events arrive within timeout
- **`session/discover.go`** — create temp directory tree with multiple JSONL files; verify detection logic
- **`render/`** — snapshot tests compare rendered strings for each block type
- **UI (`ui/model.go`)** — `teatest` package validates Update logic (key events, follow mode toggle, expand/collapse)
