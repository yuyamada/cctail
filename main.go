package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/yuyamada/cctail/session"
	"github.com/yuyamada/cctail/ui"
)

func main() {
	explicitPath := ""
	if len(os.Args) > 1 {
		explicitPath = os.Args[1]
	}
	for {
		done, err := run(explicitPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "cctail:", err)
			os.Exit(1)
		}
		if done {
			break
		}
		// done=false means 's' was pressed; re-run picker
		explicitPath = ""
	}
}

func run(sessionPath string) (done bool, err error) {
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
		if len(sessions) == 1 {
			info = sessions[0]
		} else {
			chosen, err := ui.RunPicker(sessions)
			if err != nil {
				return true, fmt.Errorf("session picker: %w", err)
			}
			if chosen == nil {
				return true, nil // user quit picker
			}
			info = *chosen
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
	messages, err := session.ParseAll(f)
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
	for _, msg := range messages {
		m.AddMessage(msg)
	}

	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())

	if watcher.IsPolling() {
		p.Send(ui.StatusMsg{Label: "polling"})
	}

	// Feed new lines from the watcher into the program.
	go func() {
		parser := session.NewParser()
		for line := range watcher.Lines() {
			msg, isToolResult, err := parser.ParseLine(line)
			if err != nil {
				continue
			}
			if isToolResult {
				p.Send(ui.ToolResultMsg{})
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

	_, err = p.Run()
	if err != nil {
		return true, err
	}

	// Both 'q' and 's' call tea.Quit. We can't distinguish them here without
	// adding a SwitchSession flag to the model. For now:
	// - If an explicit path was given on the CLI, any quit means done=true.
	// - Otherwise, always re-show picker (done=false) so 's' works correctly.
	//   The cost is that 'q' also re-shows the picker, but the user can quit
	//   from the picker with 'q'.
	if len(os.Args) > 1 {
		return true, nil
	}
	return false, nil
}
