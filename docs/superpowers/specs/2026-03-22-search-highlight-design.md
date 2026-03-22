# Search with Highlight and n/N Navigation

**Date:** 2026-03-22
**Issue:** [#2](https://github.com/yuyamada/cctail/issues/2)
**Status:** Approved

## Overview

Add `less`-style in-session search to cctail's TUI. Press `/` to enter search mode, type a query, and matching text is highlighted in the viewport. `n`/`N` navigate between matches. `Escape` clears the search.

## Requirements

- Press `/` to enter search mode; the footer updates to show the query being typed
- Search is **case-insensitive**
- Search is **incremental** — matches update on every keystroke (before Enter)
- Matching text is highlighted inline at the character level (not whole-line)
- All matches are highlighted in **yellow** (`\x1b[43m`)
- The **current match** (where `n`/`N` points) is highlighted in **orange** (`\x1b[48;5;214m`)
- Non-matching lines remain fully visible (highlight + jump, not filter)
- `n` jumps to the next match, `N` to the previous (wrapping)
- `Escape` exits search mode, clears highlights, and resets state
- Footer shows `/query  n:next  N:prev  Esc:clear` with `[idx/total]` match count when active

## Architecture

### State

Add the following fields to `ui.Model`:

```go
searchMode    bool     // true while user is typing the / query
searchQuery   string   // active search string (empty = no search)
searchMatches []int    // line indices (deduplicated, one per matching line) containing at least one match
searchIdx     int      // index into searchMatches for current match (-1 = no matches)
```

`searchIdx` must be explicitly initialized to `-1` in `NewModel()` (Go's zero value of `0` would be a false "first match selected" state). When `searchQuery == ""`, `searchIdx` is ignored entirely.

`searchMatches` stores at most one entry per line index. Multiple occurrences of the query on the same line count as one entry.

### New File: `ui/search.go`

Contains all search-specific logic, keeping `model.go` focused on event routing:

| Function | Responsibility |
|---|---|
| `ansiStrip(s string) string` | Remove CSI escape sequences; return visible text only |
| `highlightSearchInLine(line, query string, isCurrent bool) string` | ANSI-aware walk; inject highlight codes around each match |
| `(m *Model) computeSearchMatches()` | Rebuild `searchMatches` and reset `searchIdx` from `m.content` |
| `(m *Model) scrollToCurrentMatch()` | Scroll viewport to bring current match into view |
| `(m *Model) nextMatch()` | Advance `searchIdx` (wrap), scroll, refresh |
| `(m *Model) prevMatch()` | Decrement `searchIdx` (wrap), scroll, refresh |

### Highlighting Strategy

`highlightSearchInLine` uses the same ANSI-walking pattern as `insertCursorAt`:

1. Walk the input string byte-by-byte, skipping CSI sequences
2. Accumulate visible characters and record each visible character's byte offset in the original string
3. Perform case-insensitive `strings.Index` (repeated) on the accumulated visible text to find all match spans
4. Replay the original string, injecting `\x1b[43m` (yellow) or `\x1b[48;5;214m` (orange) at match start
5. At match end, inject `\x1b[49m` to reset background, then restore any pre-existing background using the same `trackBg` mechanism used by `insertCursorAt` (tracking the active background color as CSI sequences are walked). This preserves syntax-highlight backgrounds outside match spans.

**Compatibility note:** Both highlight colors (`\x1b[43m` standard color 43, and `\x1b[48;5;214m` 256-color) are correctly tracked by the existing `trackBg` function — `43` falls in the `40–47` range, and `48;` is explicitly handled. The pipeline ordering ensures `insertCursorAt` sees well-formed ANSI input:

```
content lines
  → highlightSearchInLine (for lines with matches)
  → insertCursorAt (existing cursor highlight)
  → viewport.SetContent()
```

### `computeSearchMatches` Reset Policy

After rebuilding `searchMatches`:
- If matches exist: `searchIdx = 0` (first match is immediately the current match, shown in orange during incremental typing)
- If no matches: `searchIdx = -1`

### Key Handling

In `Update()`, `searchMode` is checked first, before normal key dispatch:

**When `searchMode == true`:**
| Key | Action |
|---|---|
| Printable rune | Append to `searchQuery`, recompute, refresh |
| Backspace | Remove last rune from `searchQuery`; recompute; refresh. If `searchQuery` becomes `""`, stay in `searchMode` (empty prompt remains active, like `less`) |
| Enter | `searchMode = false`; keep query and matches; scroll to current match (index 0) |
| Escape | `searchMode = false`; clear all search state; refresh |

**When `searchMode == false` (normal mode):**
| Key | Action |
|---|---|
| `/` | `searchMode = true`; clear `searchQuery` and all match state; pressing `/` again while search is active clears and restarts |
| `n` | `nextMatch()` (no-op if `searchMatches` is empty) |
| `N` | `prevMatch()` (no-op if `searchMatches` is empty) |

**Follow mode:** pressing `/` automatically sets `followMode = false` (same behavior as pressing `k`). This prevents incoming `NewLineMsg` events from scrolling away from the matched content.

**Dispatch:** `n` and `N` are dispatched using `msg.String() == "n"` / `msg.String() == "N"` in `Update()`, consistent with the existing pattern for `g`, `G`, `f`, `s`, `q`, etc. The `SearchNext`/`SearchPrev` `key.Binding` entries in `KeyMap` are added for documentation/help purposes only and are not used for dispatch.

### `scrollToCurrentMatch`

Uses minimum-scroll policy: if the target line is already within the visible viewport window, do nothing. Otherwise, set `YOffset` to bring the line to the top of the viewport. This matches the behavior of `scrollToBlock`.

### `nextMatch` / `prevMatch` with wrapping

```
nextMatch: searchIdx = (searchIdx + 1) % len(searchMatches)
prevMatch: searchIdx = (searchIdx - 1 + len(searchMatches)) % len(searchMatches)
```

Both are no-ops when `len(searchMatches) == 0`.

### Keymap Changes (`ui/keymap.go`)

Add two bindings to `KeyMap` (for documentation only — dispatch uses `msg.String()`):

```go
SearchNext key.Binding  // key: "n"
SearchPrev key.Binding  // key: "N"
```

### Footer (`renderFooter`)

Three display states:

1. **Search input mode** (`searchMode == true`):
   `  /query_  Enter:search  Esc:clear`

2. **Search active** (`searchQuery != ""`, `searchMode == false`):
   `  /query  [2/7]  n:next  N:prev  Esc:clear`
   (or `[no match]` if `searchMatches` is empty)

3. **Normal mode** (existing behavior):
   `  [sessionID]  [L:X C:Y]  [FOLLOW]`

## File Changes

| File | Change |
|---|---|
| `ui/search.go` | New file — all search logic |
| `ui/model.go` | Add fields, wire `Update()`, update `setViewportContent()` and `renderFooter()` |
| `ui/keymap.go` | Add `SearchNext`, `SearchPrev` bindings (documentation only) |

## Testing

**`ui/search_test.go`** covers:

- `ansiStrip`: strips CSI sequences, preserves visible characters
- `highlightSearchInLine`:
  - Single match injects yellow highlight codes
  - Current match injects orange highlight codes
  - Match spanning across an embedded ANSI sequence is handled correctly
  - Background color is restored after match end (pre-existing bg preserved)
  - No match returns the original line unchanged
  - Case-insensitive match (e.g. `"Hello"` found by query `"hello"`)
  - Multiple matches on one line all highlighted
- `computeSearchMatches`:
  - Empty query produces empty `searchMatches`, `searchIdx = -1`
  - Non-empty query with matches sets `searchIdx = 0`
  - Case-insensitive matches across multiple lines
  - ANSI-embedded content lines match on visible text only
  - One entry per matching line (deduplication)
- `nextMatch` / `prevMatch`:
  - No-op when `searchMatches` is empty
  - Wraps at end/start of match list
