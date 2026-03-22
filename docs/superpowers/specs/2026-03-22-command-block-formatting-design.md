# Design: Command Block Formatting

**Date:** 2026-03-22
**Status:** Approved

## Problem

When a user types a slash command like `/clear` in Claude Code, it is recorded in the session JSONL as a user message containing raw XML-like tags:

```
<command-name>/clear</command-name>
<command-message>clear</command-message>
<command-args></command-args>
```

Additionally, a preceding `<local-command-caveat>` block (a long system notice) is also emitted as a user message. Both are currently rendered as raw text in the cctail TUI, cluttering the view.

## Goal

- Render command messages as a clean single line: `❯ /clear` (gray background 237, dim command name)
- Suppress the `<local-command-caveat>` block entirely (never rendered)

## Design

### 1. New type: `CommandBlock` (`session/types.go`)

```go
type CommandBlock struct {
    ID   string
    Name string // e.g. "/clear"
}
func (c CommandBlock) blockType() string { return "command" }
```

### 2. Parser changes (`session/parser.go`)

#### Package-level regexp

Add a compiled regexp at package level (consistent with `render/message.go` pattern), and add `"regexp"` to the import block in `parser.go`:

```go
var reCommandName = regexp.MustCompile(`<command-name>(.+?)</command-name>`)
```

#### `Parser` struct

Add `commandCount int` field alongside the existing `skillCount` and `interruptCount`:

```go
type Parser struct {
    pendingTools          map[string]*ToolCall
    lastUpdatedTool       *ToolCall
    skillCount            int
    interruptCount        int
    commandCount          int          // new
    pendingInterruptBlock *InterruptBlock
}
```

#### Detection in `parseLine` (not `parseContent`)

Following the same pattern as `[Request interrupted by user]` handling (lines 130–137), add detection in `parseLine` **after** `parseContent` returns, while the role is `RoleUser`:

```go
// Caveat block: suppress entirely (return isToolResult=true, no message emitted)
if msg.Role == RoleUser && len(blocks) == 1 {
    if tb, ok := blocks[0].(TextBlock); ok {
        if strings.HasPrefix(tb.Text, "<local-command-caveat>") {
            return msg, true, nil
        }
        if m := reCommandName.FindStringSubmatch(tb.Text); m != nil {
            id := fmt.Sprintf("command-%d", p.commandCount)
            p.commandCount++
            msg.Blocks = []Block{CommandBlock{ID: id, Name: m[1]}}
            return msg, false, nil
        }
    }
}
```

Note: caveat returns `isToolResult=true` (suppressed, no message). Command returns `false` (a new message IS emitted, with a `CommandBlock`). Do NOT set `pendingInterruptBlock` for either.

### 3. Renderer changes (`render/message.go`)

`styleDim` is defined in `render/tool.go:19` (`lipgloss.NewStyle().Foreground(lipgloss.Color("8"))`) and is accessible from `render/message.go` as they share the same package — no new style needed.

New function `CommandLine`:

```go
// CommandLine renders a local command (e.g. /clear) with ❯ prefix and gray background,
// matching the visual weight of UserText but with a dim command name.
func CommandLine(cb session.CommandBlock, width int) string {
    bgStyle := lipgloss.NewStyle().Background(lipgloss.Color("237"))
    bgWidth := width - 1
    if bgWidth > 0 {
        bgStyle = bgStyle.Width(bgWidth)
    }
    name := styleDim.Render(cb.Name)
    return bgStyle.Render(userPromptMarker + " " + name)
}
```

The `bgStyle.Render(userPromptMarker + " " + name)` pattern mirrors `UserText` exactly — the same approach is already tested there with embedded ANSI sequences.

In `Message()`, add a case for `session.CommandBlock`:

```go
case session.CommandBlock:
    sb.WriteString(CommandLine(b, opts.Width))
    sb.WriteString("\n")
```

## Files Changed

| File | Change |
|------|--------|
| `session/types.go` | Add `CommandBlock` type |
| `session/parser.go` | Add `reCommandName` var; add `commandCount` to `Parser`; detect caveat/command in `parseLine` |
| `render/message.go` | Add `CommandLine()`; handle `CommandBlock` in `Message()` |

## Visual Result

Before:
```
❯ <command-name>/clear</command-name>
   <command-message>clear</command-message>
   <command-args></command-args>
```

After:
```
❯ /clear          (gray bg 237, dim text)
```

The `<local-command-caveat>` block is no longer shown.
