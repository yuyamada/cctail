# UI Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Fix viewport drift on expand/collapse, add mouse click to toggle tool calls, and redesign the UI to match Claude Code's visual style.

**Architecture:** Three independent areas of change: (1) viewport scroll anchor fix in `ui/model.go`, (2) mouse event handling with a line→toolcall map, (3) visual redesign across `render/tool.go` and `render/message.go`.

**Tech Stack:** Go, Bubble Tea (bubbletea + bubbles/viewport), lipgloss

---

## Scope

### 1. Viewport Drift Fix

**Problem:** `toggleExpand()` unconditionally calls `m.viewport.LineDown(8)` on every expand, causing cumulative downward drift. Additionally, when a tool call above the current view is expanded, the content height increases but YOffset stays fixed, shifting visible content.

**Fix in `toggleExpand()`:**
1. Save `savedOffset := m.viewport.YOffset`
2. Update `m.expandedTools[id]`
3. Call `m.refreshViewport()` — this rebuilds content and `lineMap`
4. Restore `m.viewport.SetYOffset(savedOffset)` — Bubble Tea clamps to valid range automatically
5. Find the tool call's first content line: scan `lineMap` from index 0 and find the minimum index `i` where `lineMap[i] == id`. Call this `toolFirstLine`.
6. If `toolFirstLine >= savedOffset + m.viewport.Height` (tool is below the viewport), scroll to show it: `m.viewport.SetYOffset(toolFirstLine)`
7. Remove the old `m.viewport.LineDown(8)` call entirely
8. If follow mode is active, skip steps 4–6 and go to bottom as before

### 2. Mouse Click to Toggle

**New field on Model:**
```go
lineMap []string // index = absolute content line number, value = toolcall ID or ""
```

`lineMap` is always rebuilt inside `refreshViewport()` after `SetContent`. It is therefore always consistent with the rendered content. The sequence for a mouse-triggered toggle is: update `expandedTools` → call `refreshViewport()` (rebuilds content and `lineMap`) → apply scroll correction.

**Building `lineMap` in `refreshViewport()`:**

For each rendered message, count the number of `\n` characters in the rendered string to determine how many lines it contributes. Assign the tool call's ID to each line that belongs to a tool call block (collapsed header line = 1 line; expanded = 1 header line + N output lines). Non-tool lines get `""`.

**Mouse coordinate system:**
- `msg.Y` from `tea.MouseMsg` is 0-indexed from the top of the terminal window
- The header occupies exactly row 0 (single line, never wraps at supported widths ≥ 40)
- `absLine = m.viewport.YOffset + (msg.Y - 1)` maps screen row to content line
- If `absLine < 0` or `absLine >= len(m.lineMap)`, the click is ignored (no-op)
- Clicks on non-tool lines (`lineMap[absLine] == ""`) are also ignored (no-op)

**Mouse event handling in `Update()`:**
```go
case tea.MouseMsg:
    if msg.Type == tea.MouseLeft {
        absLine := m.viewport.YOffset + msg.Y - 1
        if absLine >= 0 && absLine < len(m.lineMap) {
            if id := m.lineMap[absLine]; id != "" {
                savedOffset := m.viewport.YOffset
                m.expandedTools[id] = !m.expandedTools[id]
                m.refreshViewport()
                m.viewport.SetYOffset(savedOffset)
            }
        }
    }
```

**Enable mouse in `main.go`:**
```go
p := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion())
```

**Remove from `ui/model.go`:** `focusedIdx`, `toolIndex`, `focusNext()`, `FocusedToolID()`, `IsToolExpanded()`, Tab/Shift+Tab key handling. These are not used externally after the redesign.

### 3. Visual Redesign (Claude Code Style)

#### Message rendering (`render/message.go`)

**Remove all message headers.** No role label, no timestamp.

**Separator between messages:** One blank line between each message.

**User messages** — visual intent: a continuous gray block spanning the full terminal width:
```
❯ first line of user text
  second line of user text
```
Implementation: split the user text by `\n`. Prefix first line with `❯ `, subsequent lines with `  `. Then join into one string and apply a single lipgloss style: `lipgloss.NewStyle().Background(lipgloss.Color("237")).Width(opts.Width).Render(joined)`. This produces a unified gray block regardless of line count.

**Assistant messages:** Text blocks rendered as plain text, no prefix, no background.

#### Tool call rendering (`render/tool.go`)

**Collapsed / in-flight:**
```
⏺ ToolName(args)
```
- In-flight: `⏺` in yellow (`lipgloss.Color("3")`)
- Success: `⏺` in green (`lipgloss.Color("2")`)
- Error: `⏺` in red (`lipgloss.Color("1")`)
- Tool name in bold white
- Args in dim gray (`lipgloss.Color("8")`)
- No background highlight (focus/tab navigation removed)

**Expanded:**
```
⏺ ToolName(args)
│ output line 1
│ output line 2
```
- Header identical to collapsed
- Each output line prefixed with `│ ` in gray (`lipgloss.Color("8")`)
- No box/border — replaces current rounded border box
- Output: `strings.TrimRight(tc.Result.Content, "\n")` split by `\n`, each line prefixed

#### Argument extraction (`render/tool.go`)

Parse `tc.Input` as `map[string]json.RawMessage`. Only consider **top-level string fields** (skip booleans, numbers, arrays, objects).

Priority order (checked in this exact order):
1. `file_path`
2. `command`
3. `pattern` — if top-level `path` field also exists as a string, append ` in <path>` (total capped at 60 chars)
4. `query`
5. Fallback: collect all top-level string keys, **sort alphabetically**, take the first; truncated to 60 chars
6. If no top-level string fields: `()`

**Truncation rule:** Hard-cut at the char limit and append `…` (U+2026). Limits: 60 chars for most fields, 40 chars for `pattern` before any ` in <path>` suffix.

Format: `ToolName(extracted_arg)` — no quotes around the arg.

#### `render.Options` changes

Remove `FocusedTool string` field. Keep `ExpandedTools map[string]bool`.

---

## Files Changed

| File | Change |
|------|--------|
| `render/tool.go` | New `⏺` format, arg extraction, `│`-prefixed expanded output, remove `focused bool` param |
| `render/message.go` | Remove headers, `❯`+gray-bg block for user, plain for assistant, blank line between messages |
| `ui/model.go` | Add `lineMap []string`, mouse handling, drift fix; remove focus fields/methods/keys; remove `FocusedTool` from render opts |
| `main.go` | Add `tea.WithMouseCellMotion()` |

---

## Out of Scope

- Minimal mode changes
- Follow mode behavior changes
- Session picker UI
- Markdown rendering of assistant text
