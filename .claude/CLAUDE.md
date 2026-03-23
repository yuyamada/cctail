# cctail Project Rules

## TUI Visual Issues

When the user reports a visual issue in the cctail TUI (rendering, colors, layout),
capture the relevant tmux pane first with the cctail-tui-debug skill before proposing
or making any code changes.

After rebuilding and restarting cctail, capture the tmux pane again with
cctail-tui-debug to confirm the fix is visually correct before reporting completion.
Do not rely on build success alone.

## PR Merge Policy

The following conditions must both be met before merging a PR. When both are
satisfied, merge without asking the user for confirmation:

1. CI (GitHub Actions) is fully green
2. AI review (Gemini) has approved — no unresolved review comments

Use `gh pr merge --merge` (not squash). If either condition is not yet met, wait
or notify the user instead of merging.
