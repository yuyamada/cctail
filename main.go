package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/yuyamada/cctail/render"
	"github.com/yuyamada/cctail/session"
	"github.com/yuyamada/cctail/ui"
)

// Build-time variables injected by goreleaser ldflags.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	// --version / -v: print version and exit.
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Printf("cctail %s (commit %s, built %s)\n", version, commit, date)
		return
	}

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
		done, nextPath, err := run(explicitPath, showPicker)
		if err != nil {
			fmt.Fprintln(os.Stderr, "cctail:", err)
			os.Exit(1)
		}
		if done {
			break
		}
		if nextPath != "" {
			// [ or ] bracket navigation: load specific session
			explicitPath = nextPath
			showPicker = false
		} else {
			// 's' was pressed: show picker
			explicitPath = ""
			showPicker = true
		}
	}
}

// dump parses a session file and prints rendered messages to stdout.
func dump(sessionPath string) error {
	f, err := os.Open(sessionPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", sessionPath, err)
	}
	defer f.Close() //nolint:errcheck
	messages, _, err := session.ParseAll(f)
	if err != nil {
		return fmt.Errorf("parse: %w", err)
	}

	// Build sub-agent index and attach SubSessions to Agent ToolCalls.
	idx, _ := session.BuildSubAgentIndex(sessionPath)
	if len(idx) > 0 {
		for mi := range messages {
			for bi := range messages[mi].Blocks {
				tc, ok := messages[mi].Blocks[bi].(session.ToolCall)
				if !ok || tc.Name != "Agent" {
					continue
				}
				if path, found := idx[tc.ID]; found {
					msgs, err := session.ParseAllFromPath(path)
					if err != nil {
						continue
					}
					meta := session.ReadSubAgentMeta(path)
					stem := strings.TrimPrefix(strings.TrimSuffix(filepath.Base(path), ".jsonl"), "agent-")
					shortID := stem
					if len(shortID) > 7 {
						shortID = shortID[:7]
					}
					tc.SubSession = &session.SubSession{
						Path:        path,
						ShortID:     shortID,
						AgentType:   meta.AgentType,
						Description: meta.Description,
						Messages:    msgs,
					}
					messages[mi].Blocks[bi] = tc
				}
			}
		}
	}

	expanded := make(map[string]bool)
	// Auto-expand Agent blocks that have sub-sessions.
	for _, msg := range messages {
		for _, block := range msg.Blocks {
			if tc, ok := block.(session.ToolCall); ok && tc.SubSession != nil {
				expanded[tc.ID] = true
			}
		}
	}

	opts := render.Options{Width: 120, ExpandedTools: expanded}
	for _, msg := range messages {
		fmt.Print(render.Message(msg, opts))
		fmt.Println("---")
	}
	return nil
}

func run(sessionPath string, showPicker bool) (done bool, nextPath string, err error) {
	var info session.SessionInfo
	var allSessions []session.SessionInfo
	sessionIdx := 0

	if sessionPath == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return true, "", fmt.Errorf("getwd: %w", err)
		}
		allSessions, err = session.Discover(cwd)
		if err != nil {
			return true, "", fmt.Errorf("discover sessions: %w", err)
		}
		if len(allSessions) == 0 {
			return true, "", fmt.Errorf("no Claude Code sessions found for %s", cwd)
		}
		if showPicker && len(allSessions) > 1 {
			chosen, err := ui.RunPicker(allSessions)
			if err != nil {
				return true, "", fmt.Errorf("picker: %w", err)
			}
			if chosen == nil {
				return true, "", nil // user quit picker without selecting
			}
			info = *chosen
		} else {
			info = allSessions[0] // auto-select most recent session
		}
		sessionPath = info.Path
		for i, s := range allSessions {
			if s.Path == sessionPath {
				sessionIdx = i
				break
			}
		}
	} else {
		info = session.SessionInfo{Path: sessionPath, ShortID: sessionPath}
		// When navigating via [ / ], discover sessions to keep AllSessions populated.
		if cwd, err2 := os.Getwd(); err2 == nil {
			allSessions, _ = session.Discover(cwd)
			for i, s := range allSessions {
				if s.Path == sessionPath {
					sessionIdx = i
					break
				}
			}
		}
	}

	// Parse existing content.
	f, err := os.Open(sessionPath)
	if err != nil {
		return true, "", fmt.Errorf("open %s: %w", sessionPath, err)
	}
	messages, parser, err := session.ParseAll(f)
	_ = f.Close()
	if err != nil {
		return true, "", fmt.Errorf("parse: %w", err)
	}
	info.MessageCount = len(messages)

	// Start file watcher.
	watcher, err := session.NewWatcher(sessionPath)
	if err != nil {
		return true, "", fmt.Errorf("watch %s: %w", sessionPath, err)
	}
	defer watcher.Close()

	// Build the Bubble Tea model.
	m := ui.NewModel(ui.Config{
		Width:       80,
		Height:      24,
		SessionInfo: info,
		AllSessions: allSessions,
		SessionIdx:  sessionIdx,
	})
	m.LoadMessages(messages)

	// Build sub-agent session index for linking Agent tool_use to child sessions.
	if idx, idxErr := session.BuildSubAgentIndex(sessionPath); idxErr == nil {
		m.SetSubAgentIndex(idx)
	}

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
				p.Send(ui.NewLineMsg{Message: msg, IsContinuation: parser.IsContinuation()})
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
		return true, "", err
	}

	// Determine the next action based on what caused the quit.
	if fm, ok := final.(ui.Model); ok {
		if np := fm.NextSessionPath(); np != "" {
			return false, np, nil // [ or ] bracket navigation
		}
		if fm.SwitchSession() {
			return false, "", nil // 's' was pressed — re-show picker
		}
	}
	return true, "", nil // 'q' or ctrl+c — done
}
