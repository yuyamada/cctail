# cctail

A terminal UI for watching Claude Code sessions in real time.

Run cctail in a side pane while Claude Code is active to see the full conversation history — tool calls, assistant responses, and user messages — with live tail-following as new content arrives.

## Features

- **Live tail** — follows new messages as Claude Code writes them
- **Collapsible tool calls** — click or keyboard-navigate to expand/collapse tool output
- **Search & filter** — press `/` to search; prefix filters like `tool:` and `error:`
- **Split view** — press `S` to compare two sessions side-by-side
- **Statistics overlay** — press `i` to see token usage, cost estimates, and session duration
- **Visual selection** — vim-style `v`/`V`/`Ctrl+V` selection with `y` to copy
- **Block focus navigation** — `J`/`K` to jump between blocks, `o` for text mode
- **Session navigation** — `[`/`]` to cycle through discovered sessions
- **Message filtering** — `1`–`5` to filter by All, User, Assistant, Tools, or Errors
- **Skill blocks** — skill injections shown as expandable blocks
- **Interrupt notices** — interrupted requests shown inline as toggleable blocks
- **Markdown rendering** — headers, bold, italic, inline code, fenced code blocks with syntax highlighting, and tables
- **Word diff** — visual highlighting of changes in Edit/Write tool outputs
- **Word wrap** — long lines (including CJK text) wrap at terminal width
- **MCP tool support** — renders tool calls via MCP protocol
- **Lazy loading** — large sessions load incrementally for fast startup

## Install

### Homebrew

```bash
brew tap yuyamada/tap
brew install cctail
```

### Go

```bash
go install github.com/yuyamada/cctail@latest
```

### Build from source

```bash
git clone https://github.com/yuyamada/cctail
cd cctail
go build -o cctail .
```

## Usage

```bash
# Auto-select the most recent Claude Code session in the current directory
cctail

# Watch a specific session file
cctail path/to/session.jsonl

# Dump a session to stdout (for debugging)
cctail --dump path/to/session.jsonl

# Show version
cctail --version
```

## Keybindings

### Navigation

| Key | Action |
|-----|--------|
| `j` / `↓` | Scroll down |
| `k` / `↑` | Scroll up (disables follow mode) |
| `g` | Go to top |
| `G` | Go to bottom (re-enables follow mode) |
| `J` | Focus next block |
| `K` | Focus previous block |
| `o` | Toggle text cursor mode inside expanded blocks |
| `O` | Toggle full expand on focused tool |
| `C` | Collapse all tools |

### Sessions

| Key | Action |
|-----|--------|
| `s` | Open session picker |
| `S` | Open split view with another session |
| `Tab` | Switch pane in split view |
| `[` / `]` | Navigate to previous / next session |

### Search & Filter

| Key | Action |
|-----|--------|
| `/` | Start search (supports `tool:`, `error:` prefixes) |
| `n` / `N` | Next / previous search match |
| `1`–`5` | Filter: All, User, Assistant, Tools, Errors |

### Selection & Other

| Key | Action |
|-----|--------|
| `v` | Character-wise visual selection |
| `V` | Line-wise visual selection |
| `Ctrl+V` | Block-wise visual selection |
| `y` | Copy focused block or visual selection |
| `i` | Toggle statistics overlay |
| `Click` | Expand / collapse tool call |
| `q` / `Ctrl+C` | Quit |

## Environment Variables

| Variable | Description |
|----------|-------------|
| `CCTAIL_FORCE_POLL` | Set to `1` to use polling instead of fsnotify |
