# cctail

A terminal UI for watching Claude Code sessions in real time.

Run cctail in a side pane while Claude Code is active to see the full conversation history — tool calls, assistant responses, and user messages — with live tail-following as new content arrives.

## Features

- **Live tail** — follows new messages as Claude Code writes them
- **Collapsible tool calls** — click any tool call to expand/collapse its output
- **Skill blocks** — skill injections shown as expandable blocks
- **Interrupt notices** — `⎿ Interrupted` shown inline when a request was interrupted
- **Markdown rendering** — headers, bold, italic, inline code, fenced code blocks
- **Word wrap** — long lines (including CJK text) wrap at terminal width
- **Session picker** — press `s` to switch to a different session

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
```

## Keybindings

| Key | Action |
|-----|--------|
| `j` / `↓` | Scroll down |
| `k` / `↑` | Scroll up (disables follow mode) |
| `g` | Go to top |
| `G` | Go to bottom (re-enables follow mode) |
| `f` | Toggle follow mode |
| `s` | Switch session |
| `q` / `Ctrl+C` | Quit |
| Click | Expand / collapse tool call |

## Environment Variables

| Variable | Description |
|----------|-------------|
| `CCTAIL_FORCE_POLL` | Set to `1` to use polling instead of fsnotify |
