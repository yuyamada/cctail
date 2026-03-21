---
name: cctail-tui-debug
description: Debug cctail TUI rendering using tmux. Use when checking if colors, prefixes, or layout look correct in the cctail pane, when restarting cctail with a new build to verify changes, or when decoding ANSI escape codes from the TUI output. Triggers on: "左のペインを確認", "capture して確認", "再起動して", "色を確認", "ANSI コード", "レンダリングを確認".
---

## Pane layout (cctail session)

| Pane | Process | Role |
|------|---------|------|
| `cctail:1.1` | cctail TUI | 確認対象 |
| `cctail:1.2` | Claude Code | tail されているセッション |
| `cctail:2.1` | zsh | カラースウォッチ表示・コマンド実行 |

## Build and restart

```bash
# ビルド
go build -o /tmp/cctail_test .

# 再起動（quit → start → session select）
tmux send-keys -t cctail:1.1 'q' '' && sleep 0.3
tmux send-keys -t cctail:1.1 '/tmp/cctail_test' Enter
sleep 1
tmux send-keys -t cctail:1.1 '' Enter
```

## Capture pane with ANSI codes

```bash
tmux capture-pane -t cctail:1.1 -p -e 2>/dev/null | python3 -c "
import sys
data = sys.stdin.buffer.read().decode('utf-8', errors='replace')
lines = data.split('\n')
for i, line in enumerate(lines[:40]):
    print(f'{i:2}: {repr(line[:200])}')
"
```

特定要素を探す場合（例: ユーザープロンプト）:
```bash
tmux capture-pane -t cctail:1.1 -p -e 2>/dev/null | python3 -c "
import sys
data = sys.stdin.buffer.read().decode('utf-8', errors='replace')
lines = data.split('\n')
for i, line in enumerate(lines):
    if '❯' in line or '⏺' in line:  # 探したい要素に変更
        start = max(0, i-1)
        for j in range(start, min(len(lines), i+4)):
            print(f'{j:2}: {repr(lines[j][:200])}')
        print('---')
" | head -60
```

## Decode color codes

ANSI コード一覧を取得:
```bash
tmux capture-pane -t cctail:1.1 -p -e | cat -v | grep -oE '\^\[\[[0-9;]+m' | sort | uniq -c | sort -rn
```

カラースウォッチを隣のペインに表示:
```bash
tmux send-keys -t cctail:2.1 'printf "\e[38;5;NNNm● color NNN\e[0m\n"' Enter
# NNN を色番号に変える
```

## Grayscale color → hex conversion

色番号 232–255 (grayscale):
```
v = 8 + (N - 232) * 10  →  hex #vvvvvv
例: 237 → 8 + 50 = 58 → #3a3a3a
    239 → 8 + 70 = 78 → #4e4e4e
    246 → 8 + 140 = 148 → #949494
```

## Common checks

- **ユーザープロンプト**: `\x1b[38;5;239m\x1b[48;5;237m❯` が期待値
- **アシスタントテキスト**: `● ` (白, スタイルなし) で始まること
- **ツール行**: `\x1b[38;5;114m⏺` (green 114) または pending `\x1b[33m⏺`
- **背景色なし行**: `\x1b[49m` が単独行として現れていないこと
