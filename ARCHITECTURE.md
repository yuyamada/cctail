# cctail Architecture

## Overview

cctail is a terminal UI for watching Claude Code session logs in real time.
It tails a Claude Code `.jsonl` session file, parses each line as it arrives,
and renders a live, scrollable view of the conversation.

```
JSONL file  →  session/  →  ui.Model  →  render/  →  Bubble Tea viewport
```

---

## Package Overview

### `main.go`

Entry point. Handles:
- CLI argument parsing (`--dump` for headless render, path for explicit session)
- Session discovery via `session.Discover(cwd)`
- The main loop: `run()` starts the Bubble Tea program and returns an action
  (quit, switch session, or bracket-navigate to another session)
- Wiring the file watcher goroutine → `tea.Program.Send()` calls

### `session/`

Stateful parser and file watcher. Three responsibilities:

| File | Purpose |
|------|---------|
| `types.go` | Domain types: `Block`, `Message`, `Role`, `ToolCall`, `Usage`, `SessionInfo` |
| `parser.go` | Incremental JSONL parser (`Parser`, `ParseAll`, `ParseLine`) |
| `watcher.go` | File tail: `Watcher` sends new lines and status events via channels |
| `discover.go` | Finds `.jsonl` session files under `~/.claude/projects/` matching the cwd |

### `render/`

Pure rendering functions. No state. Each function takes session types and
returns a styled string for the viewport.

| File | Purpose |
|------|---------|
| `message.go` | `Message()` — top-level dispatcher; `UserText`, `AssistantText`, `CommandLine` |
| `tool.go` | `ToolLine`, `ToolCollapsedPreview`, `ToolExpanded` — tool call rendering |
| `diff.go` | Intra-line diff computation for Edit/Write tools |
| `highlight.go` | Syntax highlighting for fenced code blocks |

### `ui/`

Bubble Tea model and supporting logic.

| File | Purpose |
|------|---------|
| `model.go` | `Model` — the single Bubble Tea model; Update, View, key handling |
| `filter.go` | `FilterMode` and filter matching logic |
| `keys.go` | Key binding definitions |
| `picker.go` | `RunPicker` — full-screen session selection overlay |

---

## Data Flow

```
                      ┌─────────────────────────────────────────────┐
                      │                  main.go                     │
                      │                                              │
  ~/.claude/projects/ │  session.Discover()  →  session.ParseAll()  │
  *.jsonl             │  session.NewWatcher() → goroutine            │
                      └──────────────┬──────────────────────────────┘
                                     │ tea.Msg (NewLineMsg /
                                     │         ToolResultMsg /
                                     │         InterruptMsg /
                                     │         StatusMsg)
                                     ▼
                      ┌─────────────────────────────────────────────┐
                      │              ui.Model (Update)               │
                      │                                              │
                      │  Stores []session.Message                    │
                      │  Manages expanded tool IDs                   │
                      │  Drives viewport scroll                      │
                      └──────────────┬──────────────────────────────┘
                                     │ render.Message(msg, opts)
                                     ▼
                      ┌─────────────────────────────────────────────┐
                      │             render package                   │
                      │                                              │
                      │  switch block.(type) → block renderer        │
                      │  Returns ANSI-styled string                  │
                      └──────────────┬──────────────────────────────┘
                                     │ string
                                     ▼
                         bubbles/viewport  →  terminal
```

### Streaming updates

The watcher goroutine reads new bytes from the `.jsonl` file and sends
complete lines to `parser.ParseLine()`. Parsed results are forwarded to
`tea.Program.Send()` as one of:

- `NewLineMsg` — a new `session.Message` to append
- `ToolResultMsg` — an in-flight `ToolCall` has completed; update the stored message
- `InterruptMsg` — the assistant was interrupted; append an `InterruptBlock`

---

## Block Type System

`session.Block` is a sealed interface (unexported `blockType()` method).
Known concrete types:

| Type | Source | Rendered by |
|------|--------|-------------|
| `TextBlock` | `text` content item | `AssistantText` / `UserText` |
| `ToolCall` | `tool_use` + its `tool_result` | `ToolCollapsedPreview` / `ToolExpanded` |
| `SkillBlock` | Skill injection in user turn | `SkillCollapsedPreview` / `SkillExpanded` |
| `InterruptBlock` | Request interrupted by user | `InterruptLine` |
| `CommandBlock` | Local `/command` | `CommandLine` |

Unknown block types fall through to a generic 3-line collapsed preview
(see `render/message.go` `default` case) so future API additions remain
visible rather than being silently dropped.

---

## Key Extension Points

### Adding a new block type

1. Define the struct in `session/types.go`, implement `blockType() string`
2. Add parsing logic in `session/parser.go` (`parseContent`)
3. Add a `case` in `render/message.go` `Message()` switch
4. Add a renderer function in `render/` (follow the `Collapsed`/`Expanded` pattern)
5. If expandable, handle toggle in `ui/model.go` (see `expandedTools` map)

### Adding a new key binding

1. Add to `ui/keys.go` (`KeyMap` struct + `ShortHelp`/`FullHelp`)
2. Handle the `key.Matches` case in `ui/model.go` `Update()`

### Adding a new render function

- Place in the appropriate `render/` file (tool-related → `tool.go`, markdown → `message.go`)
- Functions should be pure: take session types + width, return a `string`
- Use `lipgloss` styles defined at the top of each file
- Wrap long lines using `github.com/muesli/reflow/wrap`

---

## TUI Architecture (Bubble Tea)

cctail uses the [Bubble Tea](https://github.com/charmbracelet/bubbletea) framework:

```
tea.Program
  └── ui.Model implements tea.Model
        ├── Init() tea.Cmd        — no-op (watcher driven by goroutine)
        ├── Update(tea.Msg) ...   — handles key events, window resize, watcher msgs
        └── View() string         — renders header + viewport + status bar
```

`Model` stores:
- `messages []session.Message` — the full conversation
- `viewport viewport.Model` — the scrollable content area (from `charmbracelet/bubbles`)
- `expandedTools map[string]bool` — which tool calls are expanded
- `filter FilterMode` — current filter (All / Errors / Tools / etc.)
- `allSessions []session.SessionInfo` — for bracket navigation and the picker overlay

The viewport content is rebuilt (`rebuildViewport`) whenever messages change,
filter changes, or window size changes. Each `render.Message()` call returns a
multi-line ANSI string; the viewport joins them and handles scrolling.

---

## Development Notes

- **Tests**: `go test ./...` — render and session packages have unit tests
- **Local debug**: `./cctail --dump <path.jsonl>` prints rendered output to stdout
- **Build**: `go build ./...` — no CGO, pure Go
- **Lint**: `golangci-lint run ./...` (v1.64.x)
- **Race detector**: `go test -race ./...` (CI enforced)
