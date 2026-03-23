# cctail Project Rules

## TUI Visual Issues

When the user reports a visual issue in the cctail TUI (rendering, colors, layout),
capture the relevant tmux pane first with the cctail-tui-debug skill before proposing
or making any code changes.

After rebuilding and restarting cctail, capture the tmux pane again with
cctail-tui-debug to confirm the fix is visually correct before reporting completion.
Do not rely on build success alone.
