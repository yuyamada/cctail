# cctail

A terminal UI for watching Claude Code sessions in real time.

Run cctail in a side pane while Claude Code is active to see the full conversation history — tool calls, assistant responses, and user messages — with live tail-following as new content arrives.

## Features

- **Live tail** — follows new messages as Claude Code writes them
- **Collapsible tool calls** — expand/collapse tool output with keyboard or mouse
- **Split view** — view two sessions side by side
- **Search** — case-insensitive search with match highlighting and navigation; supports `tool:` and `error:` prefix filters
- **Message filtering** — filter by role: all, user, assistant, tools, or errors
- **Vim-style visual selection** — character, line, and block selection with clipboard copy
- **Stats overlay** — token usage, tool statistics, duration, cost estimate, and error rates
- **Syntax highlighting** — fenced code blocks highlighted with language detection
- **Markdown rendering** — headers, bold, italic, inline code, tables, fenced code blocks
- **Word-level diffs** — intra-line diff display for Edit/Update tool results
- **Word wrap** — long lines (including CJK text) wrap at terminal width
- **Session picker** — browse and switch between sessions
- **Bracket navigation** — jump between sessions with `[` and `]`
- **Skill blocks** — skill injections shown as expandable blocks
- **Interrupt notices** — `⎿ Interrupted` shown inline when a request was interrupted
- **Lazy loading** — large sessions load incrementally for fast startup

## Install

```bash
go install github.com/yuyamada/cctail@latest
```

Or build from source:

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

# Print version
cctail --version
```

## Keybindings

### Navigation

| Key | Action |
|-----|--------|
| `j` / `↓` | Scroll down |
| `k` / `↑` | Scroll up (disables follow mode) |
| `J` | Focus next block |
| `K` | Focus previous block |
| `g` | Go to top |
| `G` | Go to bottom (re-enables follow mode) |
| `f` | Toggle follow mode |
| `[` | Previous session |
| `]` | Next session |
| `Tab` | Switch pane in split view |

### Expand / Collapse

| Key | Action |
|-----|--------|
| `o` | Toggle expand/collapse focused tool call |
| `O` | Expand with full output (no line limit) |
| `C` | Collapse all tool calls |
| Click | Toggle expand/collapse on clicked block |

### Search & Filter

| Key | Action |
|-----|--------|
| `/` | Enter search mode |
| `n` | Next search match |
| `N` | Previous search match |
| `Esc` | Clear search / exit mode |
| `1` | Show all messages |
| `2` | User messages only |
| `3` | Assistant text only |
| `4` | Tool calls only |
| `5` | Error tool results only |

### Visual Selection & Copy

| Key | Action |
|-----|--------|
| `v` | Character-wise visual mode |
| `V` | Line-wise visual mode |
| `Ctrl+V` | Block (rectangular) visual mode |
| `y` | Copy focused block or selection to clipboard |

### Session & General

| Key | Action |
|-----|--------|
| `s` | Switch session |
| `S` | Toggle split view |
| `i` | Toggle stats overlay |
| `q` / `Ctrl+C` | Quit |

## Environment Variables

| Variable | Description |
|----------|-------------|
| `CCTAIL_FORCE_POLL` | Set to `1` to use polling instead of fsnotify |
