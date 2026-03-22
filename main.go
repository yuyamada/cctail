package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/yuyamada/cctail/render"
	"github.com/yuyamada/cctail/session"
	"github.com/yuyamada/cctail/ui"
)

func main() {
	// --dump <path>: render session to stdout without TUI (for debugging)
	if len(os.Args) == 3 && os.Args[1] == "--dump" {
		if err := dump(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, "cctail:", err)
			os.Exit(1)
		}
		return
	}

	explicitPath := ""
	if len(os.Args) > 1 {
		explicitPath = os.Args[1]
	}
	showPicker := false
	for {
		done, err := run(explicitPath, showPicker)
		if err != nil {
			fmt.Fprintln(os.Stderr, "cctail:", err)
			os.Exit(1)
		}
		if done {
			break
		}
		// done=false means 's' was pressed; show picker next time
		explicitPath = ""
		showPicker = true
	}
}

// dump parses a session file and prints rendered messages to stdout.
func dump(sessionPath string) error {
	f, err := os.Open(sessionPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", sessionPath, err)
	}
	defer f.Close()
	messages, _, err := session.ParseAll(f)
	if err != nil {
		return fmt.Errorf("parse: %w", err)
	}
	opts := render.Options{Width: 120}
	for _, msg := range messages {
		fmt.Print(render.Message(msg, opts))
		fmt.Println("---")
	}
	return nil
}

func run(sessionPath string, showPicker bool) (done bool, err error) {
	var info session.SessionInfo

	if sessionPath == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return true, fmt.Errorf("getwd: %w", err)
		}
		sessions, err := session.Discover(cwd)
		if err != nil {
			return true, fmt.Errorf("discover sessions: %w", err)
		}
		if len(sessions) == 0 {
			return true, fmt.Errorf("no Claude Code sessions found for %s", cwd)
		}
		if showPicker && len(sessions) > 1 {
			chosen, err := ui.RunPicker(sessions)
			if err != nil {
				return true, fmt.Errorf("picker: %w", err)
			}
			if chosen == nil {
				return true, nil // user quit picker without selecting
			}
			info = *chosen
		} else {
			info = sessions[0] // auto-select most recent session
		}
		sessionPath = info.Path
	} else {
		info = session.SessionInfo{Path: sessionPath, ShortID: sessionPath}
	}

	// Parse existing content.
	f, err := os.Open(sessionPath)
	if err != nil {
		return true, fmt.Errorf("open %s: %w", sessionPath, err)
	}
	messages, parser, err := session.ParseAll(f)
	f.Close()
	if err != nil {
		return true, fmt.Errorf("parse: %w", err)
	}
	info.MessageCount = len(messages)

	// Start file watcher.
	watcher, err := session.NewWatcher(sessionPath)
	if err != nil {
		return true, fmt.Errorf("watch %s: %w", sessionPath, err)
	}
	defer watcher.Close()

	// Build the Bubble Tea model.
	m := ui.NewModel(ui.Config{
		Width:       80,
		Height:      24,
		SessionInfo: info,
	})
	m.LoadMessages(messages)

	// Clear the visible screen area so the shell command line that launched
	// cctail doesn't appear at the top of the TUI. The scrollback buffer is
	// preserved so tmux copy mode can still scroll through past output.
	fmt.Print("\033[2J\033[H")

	p := tea.NewProgram(m, tea.WithMouseCellMotion())

	if watcher.IsPolling() {
		p.Send(ui.StatusMsg{Label: "polling"})
	}

	// Feed new lines from the watcher into the program.
	// Reuse the parser from ParseAll so pendingTools state carries over,
	// allowing tool_results that arrive just after startup to match correctly.
	go func() {
		for line := range watcher.Lines() {
			msg, isToolResult, err := parser.ParseLine(line)
			if err != nil {
				continue
			}
			if ib := parser.PendingInterruptBlock(); ib != nil {
				p.Send(ui.InterruptMsg{Block: *ib})
			} else if isToolResult {
				if tc := parser.LastUpdatedTool(); tc != nil {
					p.Send(ui.ToolResultMsg{UpdatedToolCall: *tc})
				}
			} else {
				p.Send(ui.NewLineMsg{Message: msg})
			}
		}
	}()

	// Forward status events to the model.
	go func() {
		for status := range watcher.Status() {
			p.Send(ui.StatusMsg{Label: status})
		}
	}()

	final, err := p.Run()
	if err != nil {
		return true, err
	}

	// Determine whether to re-show the picker based on what caused the quit.
	if fm, ok := final.(ui.Model); ok && fm.SwitchSession() {
		return false, nil // 's' was pressed — re-show picker
	}
	return true, nil // 'q' or ctrl+c — done
}
