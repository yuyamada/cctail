package ui

import (
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/yuyamada/cctail/session"
)

// SplitNewLineMsg delivers a new message from the split-pane watcher.
type SplitNewLineMsg struct {
	Message        session.Message
	IsContinuation bool
}

// SplitToolResultMsg delivers a completed ToolCall from the split-pane watcher.
type SplitToolResultMsg struct{ UpdatedToolCall session.ToolCall }

// SplitInterruptMsg delivers an interrupt notice from the split-pane watcher.
type SplitInterruptMsg struct{ Block session.InterruptBlock }

// SplitStatusMsg delivers a watcher status string for the split pane.
type SplitStatusMsg struct{ Label string }

// splitOpenedMsg is sent by openSplitCmd when the session has been loaded.
type splitOpenedMsg struct {
	info     session.SessionInfo
	messages []session.Message
	parser   *session.Parser
	watcher  *session.Watcher
	err      error
}

// openSplitCmd opens a session file, parses all messages, starts a watcher,
// and returns a splitOpenedMsg. Runs as a Bubble Tea Cmd so it doesn't block
// the main goroutine.
func openSplitCmd(info session.SessionInfo) tea.Cmd {
	return func() tea.Msg {
		f, err := os.Open(info.Path)
		if err != nil {
			return splitOpenedMsg{err: err}
		}
		messages, parser, err := session.ParseAll(f)
		_ = f.Close()
		if err != nil {
			return splitOpenedMsg{err: err}
		}
		watcher, err := session.NewWatcher(info.Path)
		if err != nil {
			return splitOpenedMsg{err: err}
		}
		return splitOpenedMsg{
			info:     info,
			messages: messages,
			parser:   parser,
			watcher:  watcher,
		}
	}
}

// waitForSplitLine returns a Cmd that blocks on the split watcher's channels
// and delivers one message per event. The caller re-issues this Cmd after each
// received message to keep the subscription alive.
func waitForSplitLine(lines <-chan []byte, statusCh <-chan string, parser *session.Parser) tea.Cmd {
	return func() tea.Msg {
		select {
		case line, ok := <-lines:
			if !ok {
				return nil // channel closed — stop subscription
			}
			msg, isToolResult, err := parser.ParseLine(line)
			if err != nil {
				// Skip malformed lines; re-subscribe.
				return waitForSplitLine(lines, statusCh, parser)()
			}
			if ib := parser.PendingInterruptBlock(); ib != nil {
				return SplitInterruptMsg{Block: *ib}
			}
			if isToolResult {
				if tc := parser.LastUpdatedTool(); tc != nil {
					return SplitToolResultMsg{UpdatedToolCall: *tc}
				}
				return waitForSplitLine(lines, statusCh, parser)()
			}
			return SplitNewLineMsg{Message: msg, IsContinuation: parser.IsContinuation()}
		case status, ok := <-statusCh:
			if !ok {
				return nil
			}
			return SplitStatusMsg{Label: status}
		}
	}
}
