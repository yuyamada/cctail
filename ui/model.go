package ui

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/yuyamada/cctail/render"
	"github.com/yuyamada/cctail/session"
)

// Shared overlay styles — keep in sync with render/ package conventions.
var (
	styleOverlayHeader   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	styleOverlayDim      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleOverlaySelected = lipgloss.NewStyle().Background(lipgloss.Color("235")).Foreground(lipgloss.Color("15"))
)

// clearStatusMsg is sent after a delay to reset a temporary status label.
// It only clears the label if it still matches the original value.
type clearCopiedMsg struct{ label string }

// keyRepeatThreshold is the minimum interval between processed arrow-key
// events. Repeat events that arrive faster than this are discarded, preventing
// the input buffer from continuing to scroll after the key is released.
const keyRepeatThreshold = 16 * time.Millisecond

// VisualMode tracks which kind of visual selection is active.
type VisualMode int

const (
	VisualNone  VisualMode = iota // no visual mode
	VisualChar                    // character-wise (v)
	VisualLine                    // linewise (V)
	VisualBlock                   // rectangular/block (ctrl-v)
)

// NewLineMsg carries a newly parsed message from the watcher.
type NewLineMsg struct {
	Message        session.Message
	IsContinuation bool // true = merge into previous assistant message
}

// ToolResultMsg signals that an in-flight ToolCall has received its result.
// UpdatedToolCall contains the completed ToolCall with Result populated.
type ToolResultMsg struct {
	UpdatedToolCall session.ToolCall
}

// InterruptMsg signals that the most recent message was interrupted.
// The InterruptBlock should be appended to the last rendered message.
type InterruptMsg struct {
	Block session.InterruptBlock
}

// StatusMsg updates the header status label (e.g., "[polling]", "[file removed]").
type StatusMsg struct {
	Label string
}

// Config holds startup parameters for the Model.
type Config struct {
	Width       int
	Height      int
	SessionInfo session.SessionInfo
	AllSessions []session.SessionInfo // full discovered session list for bracket navigation
	SessionIdx  int                   // index of SessionInfo within AllSessions
}

// Model is the Bubble Tea model for the main viewport.
type Model struct {
	cfg             Config
	messages        []session.Message
	content         string // cached rendered viewport content (no cursor markup)
	lineMap         []string
	expandedTools   map[string]bool
	fullExpandTools map[string]bool   // tools showing all output (no line limit)
	toolRenderCache map[string]string // key: toolID+":"+expanded+":"+resultStatus+":"+width
	focusedID       string            // block ID of keyboard-focused block; "" = no focus
	followMode      bool
	statusLabel     string
	viewport        viewport.Model
	keys            KeyMap
	width           int
	height          int
	switchSession   bool
	nextSessionPath string // non-empty when [ or ] was pressed; path to load next
	cursorLine      int    // absolute line index into lineMap / content lines
	cursorCol       int    // visual column index within the cursor line
	textMode        bool   // true = text cursor visible inside expanded block; false = block navigation

	// Search state
	searchMode    bool          // true while user is typing the / query
	searchQuery   string        // active search string (empty = no search)
	searchMatches []searchMatch // per-occurrence match positions (line + visible rune col)
	searchIdx     int           // current match index (-1 = none)

	// Filter state
	filterMode FilterMode // active message type filter

	// Stats overlay
	statsMode bool // true when the stats overlay is visible

	// Split view state
	splitPane      *Model           // non-nil when split view is open
	activePaneLeft bool             // true = left (main) pane has keyboard focus
	splitWatcher   *session.Watcher // owns the second-pane watcher (Close on split exit)
	splitParser    *session.Parser  // parser state for the split watcher

	// Session selector overlay (opened with S key)
	selectorMode bool
	selectorIdx  int

	// Lazy loading: renderOffset is the index into m.messages of the first message
	// that has been rendered into m.content/m.lineMap. Messages before renderOffset
	// are deferred until the user scrolls up close to the top of the rendered window.
	// renderOffset == 0 means all messages from the beginning are rendered.
	renderOffset int

	// Key-repeat throttle: track when the last arrow key was processed so
	// we can discard events that arrive faster than keyRepeatThreshold.
	lastArrowTime time.Time
	lastArrowDir  string // "up" or "down"; used only for arrow key throttling (not j/k)

	// Visual selection mode (vim-style v / V / ctrl-v).
	visualMode      VisualMode
	visualStartLine int // line where selection began (inclusive)
	visualEndLine   int // line where selection currently ends (inclusive)

	// Sub-agent session index: parentToolUseID → session file path
	subAgentIndex session.SubAgentIndex
}

// toolCacheKey returns a cache key for a tool call render, encoding all inputs
// that affect the rendered output.
const expandedMaxLines = 100

func toolCacheKey(tc session.ToolCall, expanded bool, fullExpand bool, width int) string {
	rs := "nil"
	if tc.Result != nil {
		if tc.Result.IsError {
			rs = "err"
		} else {
			rs = "ok"
		}
	}
	return fmt.Sprintf("%s:%v:%v:%s:%d", tc.ID, expanded, fullExpand, rs, width)
}

// NewModel creates a Model with follow mode on and no messages.
func NewModel(cfg Config) Model {
	vp := viewport.New(cfg.Width, cfg.Height-2)
	return Model{
		cfg:        cfg,
		followMode: true,
		// expandedTools tracks which tool call IDs are currently expanded.
		// The map is intentionally shared across Model value copies (Bubble Tea's
		// single-threaded event loop ensures this is safe).
		expandedTools:   make(map[string]bool),
		fullExpandTools: make(map[string]bool),
		toolRenderCache: make(map[string]string),
		viewport:        vp,
		keys:            DefaultKeyMap(),
		width:           cfg.Width,
		height:          cfg.Height,
		searchIdx:       -1,
		activePaneLeft:  true,
	}
}

// FollowMode reports whether follow mode is active.
func (m Model) FollowMode() bool { return m.followMode }

// FocusedID returns the ID of the currently keyboard-focused block, or "" if none.
func (m Model) FocusedID() string { return m.focusedID }

// TextMode reports whether the model is in text-cursor mode (true) or block-navigation mode (false).
func (m Model) TextMode() bool { return m.textMode }

// ViewportYOffset returns the current viewport Y offset (top visible line).
func (m Model) ViewportYOffset() int { return m.viewport.YOffset }

// CursorLine returns the absolute line index of the text cursor.
func (m Model) CursorLine() int { return m.cursorLine }

// SwitchSession reports whether the model quit via the 's' key (session switch).
func (m Model) SwitchSession() bool { return m.switchSession }

// NextSessionPath returns the session path to load when [ or ] was pressed,
// or "" if no bracket navigation occurred.
func (m Model) NextSessionPath() string { return m.nextSessionPath }

// SetSubAgentIndex sets the sub-agent session index for linking Agent tool_use
// blocks to their child sessions.
func (m *Model) SetSubAgentIndex(idx session.SubAgentIndex) {
	m.subAgentIndex = idx
}

// HasSubAgent reports whether a tool call ID has a linked sub-agent session.
func (m *Model) HasSubAgent(toolID string) bool {
	if m.subAgentIndex == nil {
		return false
	}
	_, ok := m.subAgentIndex[toolID]
	return ok
}

// SetFocusedID sets the currently focused block ID (exported for testing).
func (m *Model) SetFocusedID(id string) {
	m.focusedID = id
}

// ToggleExpandFocused toggles expansion of the currently focused block (exported for testing).
func (m *Model) ToggleExpandFocused() {
	m.toggleExpand(m.focusedID)
}

// FindToolCallInMessages searches all messages for a ToolCall with the given ID.
// Returns a pointer to a copy, or nil if not found.
func (m *Model) FindToolCallInMessages(id string) *session.ToolCall {
	for mi := range m.messages {
		for bi := range m.messages[mi].Blocks {
			if tc, ok := m.messages[mi].Blocks[bi].(session.ToolCall); ok && tc.ID == id {
				return &tc
			}
		}
	}
	return nil
}

// ViewportContent returns the current rendered content string (exported for testing).
func (m *Model) ViewportContent() string {
	return m.content
}

// BlockOrder returns the IDs of all focusable blocks in document order (exported for testing).
func (m *Model) BlockOrder() []string {
	return m.blockOrder()
}

// lazyLoadChunk is the number of messages to render per lazy-load step when
// the user scrolls up toward unrendered history.
const lazyLoadChunk = 50

// lazyInitialWindow is the maximum number of messages rendered on startup.
// For sessions larger than this, older messages are loaded on demand as the
// user scrolls toward the top.
const lazyInitialWindow = 100

// LoadMessages bulk-loads messages. For large sessions, only the most recent
// lazyInitialWindow messages are rendered at startup; older messages are loaded
// incrementally as the user scrolls up.
func (m *Model) LoadMessages(msgs []session.Message) {
	m.messages = msgs
	if len(msgs) > lazyInitialWindow {
		m.renderOffset = len(msgs) - lazyInitialWindow
	} else {
		m.renderOffset = 0
	}
	m.refreshViewport()
	m.viewport.GotoBottom()
}

// AddMessage appends a single message incrementally (O(1)) without a full rebuild.
func (m *Model) AddMessage(msg session.Message) {
	m.messages = append(m.messages, msg)
	c, lines := m.renderMessageBlocks(msg)
	if c == "" {
		return // no renderable blocks (e.g. thinking-only); skip separator too
	}
	if m.content != "" {
		m.content += strings.Repeat(" ", m.width) + "\n"
		m.lineMap = append(m.lineMap, "")
	}
	m.content += c
	m.lineMap = append(m.lineMap, lines...)
	m.setViewportContent()
}

// MergeIntoLast merges a continuation assistant message into the last message.
// It updates the data model and does a full viewport refresh since the last
// message's rendered block layout has changed.
func (m *Model) MergeIntoLast(msg session.Message) {
	if len(m.messages) == 0 {
		m.AddMessage(msg)
		return
	}
	last := &m.messages[len(m.messages)-1]
	last.Blocks = append(last.Blocks, msg.Blocks...)
	// Last-entry-wins: output_tokens is cumulative within a request.
	last.Usage = msg.Usage
	m.refreshViewport()
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.height = msg.Height
		if m.splitPane != nil {
			halfW := msg.Width / 2
			rightW := msg.Width - halfW - 1 // -1 for divider column
			m.width = halfW
			m.viewport.Width = halfW
			m.viewport.Height = msg.Height - 2
			m.toolRenderCache = make(map[string]string)
			m.refreshViewport()
			m.splitPane.width = rightW
			m.splitPane.viewport.Width = rightW
			m.splitPane.viewport.Height = msg.Height - 2
			m.splitPane.toolRenderCache = make(map[string]string)
			m.splitPane.refreshViewport()
		} else {
			m.width = msg.Width
			m.viewport.Width = msg.Width
			m.viewport.Height = msg.Height - 2
			m.toolRenderCache = make(map[string]string)
			m.refreshViewport()
		}
		if m.followMode {
			m.viewport.GotoBottom()
		}

	case NewLineMsg:
		if msg.IsContinuation {
			m.MergeIntoLast(msg.Message)
		} else {
			m.AddMessage(msg.Message)
		}
		if m.followMode {
			m.viewport.GotoBottom()
		}

	case ToolResultMsg:
		if msg.UpdatedToolCall.ID != "" {
			for i, smsg := range m.messages {
				for j, b := range smsg.Blocks {
					if tc, ok := b.(session.ToolCall); ok && tc.ID == msg.UpdatedToolCall.ID {
						m.messages[i].Blocks[j] = msg.UpdatedToolCall
					}
				}
			}
		}
		m.refreshViewport()

	case InterruptMsg:
		if len(m.messages) > 0 {
			last := len(m.messages) - 1
			m.messages[last].Blocks = append(m.messages[last].Blocks, msg.Block)
		}
		m.refreshViewport()

	case StatusMsg:
		m.statusLabel = msg.Label

	case clearCopiedMsg:
		if m.statusLabel == msg.label {
			m.statusLabel = ""
		}

	case splitOpenedMsg:
		if msg.err != nil {
			m.statusLabel = "split failed"
			return m, nil
		}
		halfW := m.width / 2
		rightW := m.width - halfW - 1
		splitModel := NewModel(Config{
			Width:       rightW,
			Height:      m.height,
			SessionInfo: msg.info,
			AllSessions: m.cfg.AllSessions,
		})
		splitModel.LoadMessages(msg.messages)
		m.splitPane = &splitModel
		m.splitWatcher = msg.watcher
		m.splitParser = msg.parser
		// Resize left pane to half-width.
		m.width = halfW
		m.viewport.Width = halfW
		m.toolRenderCache = make(map[string]string)
		m.refreshViewport()
		return m, waitForSplitLine(msg.watcher.Lines(), msg.watcher.Status(), msg.parser)

	case SplitNewLineMsg:
		if m.splitPane == nil {
			return m, nil
		}
		if msg.IsContinuation {
			m.splitPane.MergeIntoLast(msg.Message)
		} else {
			m.splitPane.AddMessage(msg.Message)
		}
		if m.splitPane.followMode {
			m.splitPane.viewport.GotoBottom()
		}
		return m, waitForSplitLine(m.splitWatcher.Lines(), m.splitWatcher.Status(), m.splitParser)

	case SplitToolResultMsg:
		if m.splitPane == nil {
			return m, nil
		}
		sp := m.splitPane
		for i, smsg := range sp.messages {
			for j, b := range smsg.Blocks {
				if tc, ok := b.(session.ToolCall); ok && tc.ID == msg.UpdatedToolCall.ID {
					sp.messages[i].Blocks[j] = msg.UpdatedToolCall
				}
			}
		}
		sp.refreshViewport()
		return m, waitForSplitLine(m.splitWatcher.Lines(), m.splitWatcher.Status(), m.splitParser)

	case SplitInterruptMsg:
		if m.splitPane == nil {
			return m, nil
		}
		sp := m.splitPane
		if len(sp.messages) > 0 {
			last := len(sp.messages) - 1
			sp.messages[last].Blocks = append(sp.messages[last].Blocks, msg.Block)
		}
		sp.refreshViewport()
		return m, waitForSplitLine(m.splitWatcher.Lines(), m.splitWatcher.Status(), m.splitParser)

	case SplitStatusMsg:
		if m.splitPane != nil {
			m.splitPane.statusLabel = msg.Label
		}
		return m, waitForSplitLine(m.splitWatcher.Lines(), m.splitWatcher.Status(), m.splitParser)

	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			absLine := m.viewport.YOffset + msg.Y
			if absLine >= 0 && absLine < len(m.lineMap) {
				m.toggleExpand(m.lineMap[absLine])
			}
			return m, nil // left click fully handled; don't forward to viewport
		}

	case tea.KeyMsg:
		// Session selector overlay intercepts all keys.
		if m.selectorMode {
			switch {
			case msg.Type == tea.KeyEscape:
				m.selectorMode = false
			case msg.String() == "j" || msg.Type == tea.KeyDown:
				if n := len(m.cfg.AllSessions); n > 0 {
					m.selectorIdx = (m.selectorIdx + 1) % n
				}
			case msg.String() == "k" || msg.Type == tea.KeyUp:
				if n := len(m.cfg.AllSessions); n > 0 {
					m.selectorIdx = (m.selectorIdx - 1 + n) % n
				}
			case msg.Type == tea.KeyEnter:
				if len(m.cfg.AllSessions) > 0 {
					selected := m.cfg.AllSessions[m.selectorIdx]
					m.selectorMode = false
					return m, openSplitCmd(selected)
				}
			}
			return m, nil
		}

		// Global keys — always handled by the outer model regardless of active pane.
		// This includes any key that could trigger tea.Quit or session navigation,
		// which must not be forwarded to the split pane's Update.
		// Exception: in search mode, only Ctrl-C quits; letter keys are search input.
		switch {
		case msg.Type == tea.KeyCtrlC:
			return m, tea.Quit
		case msg.String() == "q" && !m.searchMode:
			return m, tea.Quit
		case msg.String() == "S" && !m.searchMode:
			switch {
			case m.splitPane != nil:
				m.closeSplit()
			case len(m.cfg.AllSessions) > 0:
				m.selectorMode = true
				m.selectorIdx = 0
			default:
				m.statusLabel = "no sessions available"
				return m, tea.Tick(2*time.Second, func(time.Time) tea.Msg {
					return clearCopiedMsg{label: "no sessions available"}
				})
			}
			return m, nil
		case msg.Type == tea.KeyTab && m.splitPane != nil:
			m.activePaneLeft = !m.activePaneLeft
			m.setViewportContent()
			m.splitPane.setViewportContent()
			return m, nil
		// [, ], s always navigate the main (left) session, regardless of active pane.
		// In search mode these keys are treated as search input, not navigation.
		case msg.String() == "[" && !m.searchMode:
			all := m.cfg.AllSessions
			idx := m.cfg.SessionIdx
			if len(all) > 0 && idx > 0 {
				m.nextSessionPath = all[idx-1].Path
				return m, tea.Quit
			}
			m.statusLabel = "no older session"
			return m, tea.Tick(2*time.Second, func(time.Time) tea.Msg { return clearCopiedMsg{label: "no older session"} })
		case msg.String() == "]" && !m.searchMode:
			all := m.cfg.AllSessions
			idx := m.cfg.SessionIdx
			if len(all) > 0 && idx < len(all)-1 {
				m.nextSessionPath = all[idx+1].Path
				return m, tea.Quit
			}
			m.statusLabel = "no newer session"
			return m, tea.Tick(2*time.Second, func(time.Time) tea.Msg { return clearCopiedMsg{label: "no newer session"} })
		case msg.String() == "s" && !m.searchMode:
			m.switchSession = true
			return m, tea.Quit
		}

		// Forward all other keys to the right (split) pane when it is active.
		if !m.activePaneLeft && m.splitPane != nil {
			newSplit, cmd := m.splitPane.Update(msg)
			if sm, ok := newSplit.(Model); ok {
				*m.splitPane = sm
			}
			return m, cmd
		}

		// Search mode intercepts remaining keys for the left (active) pane.
		if m.searchMode {
			switch msg.Type {
			case tea.KeyEscape:
				m.searchMode = false
				m.searchQuery = ""
				m.searchMatches = nil
				m.searchIdx = -1
				m.setViewportContent()
			case tea.KeyEnter:
				m.searchMode = false
				m.syncFocusToSearchMatch()
				m.scrollToCurrentMatch()
				m.setViewportContent()
			case tea.KeyBackspace:
				if len(m.searchQuery) > 0 {
					runes := []rune(m.searchQuery)
					m.searchQuery = string(runes[:len(runes)-1])
					m.computeSearchMatches()
					m.setViewportContent()
				}
			default:
				if msg.Type == tea.KeyRunes {
					m.searchQuery += msg.String()
					m.computeSearchMatches()
					m.setViewportContent()
				}
			}
			return m, nil
		}
		switch {
		case msg.String() == "/":
			m.searchMode = true
			m.searchQuery = ""
			m.searchMatches = nil
			m.searchIdx = -1
			m.followMode = false
			m.setViewportContent()
			return m, nil
		case msg.Type == tea.KeyEscape && m.statsMode:
			m.statsMode = false
			return m, nil
		case msg.Type == tea.KeyEscape && m.visualMode != VisualNone:
			// Exit visual mode.
			m.visualMode = VisualNone
			m.setViewportContent()
			return m, nil
		case msg.Type == tea.KeyEscape && m.searchQuery != "":
			m.searchQuery = ""
			m.searchMatches = nil
			m.searchIdx = -1
			m.setViewportContent()
			return m, nil
		case msg.String() == "v" && m.visualMode == VisualNone:
			// Enter character-wise visual mode.
			m.visualMode = VisualChar
			m.visualStartLine = m.cursorLine
			m.visualEndLine = m.cursorLine
			m.setViewportContent()
			return m, nil
		case msg.String() == "V" && m.visualMode == VisualNone:
			// Enter linewise visual mode.
			m.visualMode = VisualLine
			m.visualStartLine = m.cursorLine
			m.visualEndLine = m.cursorLine
			m.setViewportContent()
			return m, nil
		case msg.Type == tea.KeyCtrlV && m.visualMode == VisualNone:
			// Enter block/rectangular visual mode.
			m.visualMode = VisualBlock
			m.visualStartLine = m.cursorLine
			m.visualEndLine = m.cursorLine
			m.setViewportContent()
			return m, nil
		case msg.String() == "i":
			m.statsMode = !m.statsMode
			return m, nil
		case msg.String() == "n":
			m.nextMatch() // no-op when searchMatches is empty
			return m, nil
		case msg.String() == "N":
			m.prevMatch() // no-op when searchMatches is empty
			return m, nil
		case msg.Type == tea.KeyEscape && m.textMode:
			// Exit text mode without collapsing the block.
			m.textMode = false
			m.moveCursorToBlock(m.focusedID)
			m.setViewportContent()
			return m, nil
		case m.textMode && msg.String() == "j":
			// Text mode: move cursor down, crossing into the next block if needed.
			_, hi := m.blockLineRange(m.focusedID)
			next := m.cursorLine + 1
			if next <= hi {
				m.cursorLine = next
				m.setViewportContent()
			} else {
				// Cross into the next block.
				order := m.blockOrder()
				for i, id := range order {
					if id == m.focusedID && i+1 < len(order) {
						m.focusedID = order[i+1]
						lo2, _ := m.blockLineRange(m.focusedID)
						m.cursorLine = lo2
						break
					}
				}
				// Rebuild content so the focus border moves to the new block.
				m.refreshViewport()
			}
			// Scroll viewport down if cursor went off-screen
			if m.cursorLine >= m.viewport.YOffset+m.viewport.Height {
				m.viewport.SetYOffset(m.cursorLine - m.viewport.Height + 1)
			}
			return m, nil
		case m.textMode && msg.Type == tea.KeyDown:
			// Text mode: scroll viewport down by 1 line without moving cursor.
			now := time.Now()
			if m.lastArrowDir == "down" && now.Sub(m.lastArrowTime) < keyRepeatThreshold {
				return m, nil
			}
			m.lastArrowDir = "down"
			m.lastArrowTime = now

			maxOffset := len(m.lineMap) - m.viewport.Height
			if maxOffset < 0 {
				maxOffset = 0
			}
			newOffset := m.viewport.YOffset + 1
			if newOffset > maxOffset {
				newOffset = maxOffset
			}
			if newOffset >= maxOffset {
				m.followMode = true
			}
			m.viewport.SetYOffset(newOffset)
			// Clamp cursor into visible area.
			if m.cursorLine < newOffset {
				m.cursorLine = newOffset
				m.focusedID = m.lineMap[m.cursorLine]
				m.refreshViewport()
			} else {
				m.setViewportContent()
			}
			return m, nil
		case m.textMode && msg.String() == "k":
			// Text mode: move cursor up, crossing into the previous block if needed.
			lo, _ := m.blockLineRange(m.focusedID)
			prev := m.cursorLine - 1
			if prev >= lo {
				m.cursorLine = prev
				m.setViewportContent()
			} else {
				// Cross into the previous block.
				order := m.blockOrder()
				for i, id := range order {
					if id == m.focusedID && i > 0 {
						m.focusedID = order[i-1]
						_, hi2 := m.blockLineRange(m.focusedID)
						m.cursorLine = hi2
						break
					}
				}
				// Rebuild content so the focus border moves to the new block.
				m.refreshViewport()
			}
			// Scroll viewport up if cursor went off-screen
			if m.cursorLine < m.viewport.YOffset {
				m.viewport.SetYOffset(m.cursorLine)
			}
			// Lazy loading: load more history when reaching the top.
			m.maybeLoadMore()
			return m, nil
		case m.textMode && msg.Type == tea.KeyUp:
			// Text mode: scroll viewport up by 1 line without moving cursor.
			m.followMode = false
			now := time.Now()
			if m.lastArrowDir == "up" && now.Sub(m.lastArrowTime) < keyRepeatThreshold {
				return m, nil
			}
			m.lastArrowDir = "up"
			m.lastArrowTime = now

			newOffset := m.viewport.YOffset - 1
			if newOffset < 0 {
				newOffset = 0
			}
			m.viewport.SetYOffset(newOffset)
			// Clamp cursor into visible area.
			bottom := newOffset + m.viewport.Height - 1
			if m.cursorLine > bottom {
				m.cursorLine = bottom
				if m.cursorLine >= 0 && m.cursorLine < len(m.lineMap) {
					m.focusedID = m.lineMap[m.cursorLine]
				}
				m.refreshViewport()
			} else {
				m.setViewportContent()
			}
			m.maybeLoadMore()
			return m, nil
		case m.textMode && (msg.String() == "l" || msg.Type == tea.KeyRight):
			m.cursorCol++
			m.setViewportContent()
			return m, nil
		case m.textMode && (msg.String() == "h" || msg.Type == tea.KeyLeft):
			if m.cursorCol > 1 {
				m.cursorCol--
			}
			m.setViewportContent()
			return m, nil
		case msg.String() == "j":
			// Block mode: move to next block.
			ids := m.blockOrder()
			if len(ids) > 0 {
				m.followMode = false
				idx := focusedIndex(ids, m.focusedID)
				next := idx + 1
				if idx == -1 {
					next = 0
				} else if next >= len(ids) {
					// At last block — enable follow mode.
					m.followMode = true
					m.viewport.GotoBottom()
					return m, nil
				}
				m.focusedID = ids[next]
				m.moveCursorToBlock(m.focusedID)
				// Extend visual selection if active.
				if m.visualMode != VisualNone {
					m.visualEndLine = m.cursorLine
				}
				m.refreshViewport()
				m.scrollToBlock(m.focusedID)
			}
			return m, nil
		case msg.Type == tea.KeyDown:
			// Block mode: scroll viewport down by 1 line without moving focus.
			now := time.Now()
			if m.lastArrowDir == "down" && now.Sub(m.lastArrowTime) < keyRepeatThreshold {
				return m, nil
			}
			m.lastArrowDir = "down"
			m.lastArrowTime = now

			maxOffset := len(m.lineMap) - m.viewport.Height
			if maxOffset < 0 {
				maxOffset = 0
			}
			newOffset := m.viewport.YOffset + 1
			if newOffset >= maxOffset {
				newOffset = maxOffset
				m.followMode = true
			} else {
				m.followMode = false
			}
			m.viewport.SetYOffset(newOffset)
			// Clamp focused block into visible area.
			if m.focusedID != "" {
				lo, hi := m.blockLineRange(m.focusedID)
				if hi < newOffset {
					// Focused block scrolled off above — move focus to first visible block.
					m.clampFocusToViewport(false)
				} else if lo >= newOffset+m.viewport.Height {
					// Focused block scrolled off below — move focus to last visible block.
					m.clampFocusToViewport(true)
				}
			}
			m.setViewportContent()
			return m, nil
		case msg.String() == "k":
			// Block mode: move to previous block.
			m.followMode = false
			ids := m.blockOrder()
			if len(ids) > 0 {
				idx := focusedIndex(ids, m.focusedID)
				var next int
				switch idx {
				case -1:
					next = len(ids) - 1
				case 0:
					next = 0
				default:
					next = idx - 1
				}
				m.focusedID = ids[next]
				m.moveCursorToBlock(m.focusedID)
				// Extend visual selection if active.
				if m.visualMode != VisualNone {
					m.visualEndLine = m.cursorLine
				}
				m.refreshViewport()
				m.scrollToBlock(m.focusedID)
			}
			// Lazy loading: load more history when reaching the top.
			m.maybeLoadMore()
			return m, nil
		case msg.Type == tea.KeyUp:
			// Block mode: scroll viewport up by 1 line without moving focus.
			now := time.Now()
			if m.lastArrowDir == "up" && now.Sub(m.lastArrowTime) < keyRepeatThreshold {
				return m, nil
			}
			m.lastArrowDir = "up"
			m.lastArrowTime = now

			m.followMode = false
			newOffset := m.viewport.YOffset - 1
			if newOffset < 0 {
				newOffset = 0
			}
			m.viewport.SetYOffset(newOffset)
			// Clamp focused block into visible area.
			if m.focusedID != "" {
				lo, hi := m.blockLineRange(m.focusedID)
				if hi < newOffset {
					// Focused block scrolled off above — move focus to first visible block.
					m.clampFocusToViewport(false)
				} else if lo >= newOffset+m.viewport.Height {
					// Focused block scrolled off below — move focus to last visible block.
					m.clampFocusToViewport(true)
				}
			}
			m.setViewportContent()
			m.maybeLoadMore()
			return m, nil
		case key.Matches(msg, m.keys.FocusNext):
			ids := m.blockOrder()
			if len(ids) > 0 {
				m.followMode = false
				idx := focusedIndex(ids, m.focusedID)
				next := idx + 1
				if idx == -1 {
					next = 0 // no focus: go to first
				} else if next >= len(ids) {
					next = len(ids) - 1 // at last: stay
				}
				m.focusedID = ids[next]
				m.moveCursorToBlock(m.focusedID)
				m.refreshViewport()
				m.scrollToBlock(m.focusedID)
			}
			return m, nil
		case key.Matches(msg, m.keys.FocusPrev):
			ids := m.blockOrder()
			if len(ids) > 0 {
				m.followMode = false
				idx := focusedIndex(ids, m.focusedID)
				var next int
				switch idx {
				case -1:
					next = len(ids) - 1 // no focus: go to last
				case 0:
					next = 0 // at first: stay
				default:
					next = idx - 1
				}
				m.focusedID = ids[next]
				m.moveCursorToBlock(m.focusedID)
				m.refreshViewport()
				m.scrollToBlock(m.focusedID)
			}
			return m, nil
		case key.Matches(msg, m.keys.Expand):
			if m.textMode {
				// In text mode: collapse the block and return to block mode.
				m.textMode = false
				m.toggleExpand(m.focusedID)
			} else if m.focusedID != "" {
				// In block mode: expand the block and enter text mode.
				if !m.expandedTools[m.focusedID] {
					m.toggleExpand(m.focusedID)
				}
				m.textMode = true
				m.moveCursorToBlock(m.focusedID)
				m.setViewportContent()
			}
			return m, nil
		case key.Matches(msg, m.keys.ExpandFull):
			if m.focusedID != "" && m.expandedTools[m.focusedID] {
				m.fullExpandTools[m.focusedID] = !m.fullExpandTools[m.focusedID]
				m.toolRenderCache = make(map[string]string)
				m.refreshViewport()
				if m.searchQuery != "" {
					m.computeSearchMatches()
					m.setViewportContent()
				}
			}
			return m, nil
		case key.Matches(msg, m.keys.CollapseAll):
			m.expandedTools = make(map[string]bool)
			m.fullExpandTools = make(map[string]bool)
			m.focusedID = ""
			m.textMode = false
			m.refreshViewport()
			return m, nil
		case msg.String() == "g":
			m.textMode = false
			m.cursorLine = 0
			m.cursorCol = 1
			m.followMode = false
			m.viewport.GotoTop()
			if len(m.lineMap) > 0 {
				m.focusedID = m.lineMap[0]
			}
			m.refreshViewport()
			return m, nil
		case msg.String() == "G":
			m.textMode = false
			m.viewport.GotoBottom()
			// Place cursor at the last non-empty line of content.
			last := len(m.lineMap) - 1
			for last > 0 && m.lineMap[last] == "" {
				last--
			}
			m.cursorLine = last
			m.cursorCol = 1
			m.followMode = true
			if last >= 0 {
				m.focusedID = m.lineMap[last]
			}
			m.refreshViewport()
			return m, nil
		case msg.String() == "1":
			m.filterMode = FilterAll
			m.refreshViewport()
			return m, nil
		case msg.String() == "2":
			m.filterMode = FilterUser
			m.refreshViewport()
			return m, nil
		case msg.String() == "3":
			m.filterMode = FilterAssistant
			m.refreshViewport()
			return m, nil
		case msg.String() == "4":
			m.filterMode = FilterTools
			m.refreshViewport()
			return m, nil
		case msg.String() == "5":
			m.filterMode = FilterErrors
			m.refreshViewport()
			return m, nil
		case msg.String() == "y":
			var text string
			if m.visualMode != VisualNone {
				// Copy the visually selected range of lines.
				text = m.visualSelectionText()
				m.visualMode = VisualNone
				m.setViewportContent()
			} else {
				text = m.focusedBlockText()
			}
			if text != "" {
				if err := copyToClipboard(text); err == nil {
					m.statusLabel = "copied!"
					return m, tea.Tick(2*time.Second, func(time.Time) tea.Msg {
						return clearCopiedMsg{label: "copied!"}
					})
				}
			}
			return m, nil
		}
	}

	prevOffset := m.viewport.YOffset
	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	// Auto follow: enable when viewport reaches bottom, disable on upward scroll.
	if m.viewport.AtBottom() {
		m.followMode = true
	} else if m.viewport.YOffset < prevOffset {
		m.followMode = false
	}
	// Lazy loading: extend render window when scrolling up toward unrendered history.
	m.maybeLoadMore()
	return m, cmd
}

func (m Model) View() string {
	if m.selectorMode {
		return m.renderSelectorOverlay()
	}
	if m.splitPane != nil {
		return m.renderSplitView()
	}
	footer := m.renderFooter()
	if m.statsMode {
		overlay := m.renderStats()
		return lipgloss.JoinVertical(lipgloss.Left, overlay, footer)
	}
	return lipgloss.JoinVertical(lipgloss.Left, m.viewport.View(), footer)
}

func (m Model) renderFooter() string {
	return m.renderFooterPadded(true, m.width)
}

// renderFooterPadded renders the status footer padded to width.
// isActive controls the text color: active pane is brighter than inactive.
func (m Model) renderFooterPadded(isActive bool, width int) string {
	var style lipgloss.Style
	if isActive {
		style = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
	} else {
		style = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	}
	if m.visualMode != VisualNone {
		var modeLabel string
		switch m.visualMode {
		case VisualChar:
			modeLabel = "VISUAL"
		case VisualLine:
			modeLabel = "VISUAL LINE"
		case VisualBlock:
			modeLabel = "VISUAL BLOCK"
		}
		selStart, selEnd := m.visualStartLine, m.visualEndLine
		if selStart > selEnd {
			selStart, selEnd = selEnd, selStart
		}
		lineCount := selEnd - selStart + 1
		return style.Width(width).Render(fmt.Sprintf("  [%s]  %d lines selected  y:copy  Esc:cancel", modeLabel, lineCount))
	}
	if m.searchMode {
		return style.Width(width).Render(fmt.Sprintf("  /%s  Enter:search  Esc:clear", m.searchQuery))
	}
	if m.searchQuery != "" {
		var matchInfo string
		if len(m.searchMatches) > 0 {
			matchInfo = fmt.Sprintf("  [%d/%d]", m.searchIdx+1, len(m.searchMatches))
		} else {
			matchInfo = "  [no match]"
		}
		return style.Width(width).Render(fmt.Sprintf("  /%s%s  n:next  N:prev  Esc:clear", m.searchQuery, matchInfo))
	}
	sid := m.cfg.SessionInfo.ShortID
	var modeLabel string
	if m.textMode {
		modeLabel = "TEXT"
	} else {
		modeLabel = "BLOCK"
	}
	parts := fmt.Sprintf("  [%s]  [%s]", sid, modeLabel)
	if m.textMode {
		parts += fmt.Sprintf("  [L:%d C:%d]", m.cursorLine, m.cursorCol)
	}
	if n := len(m.cfg.AllSessions); n > 1 {
		parts += fmt.Sprintf("  [%d/%d]", m.cfg.SessionIdx+1, n)
	}
	if m.followMode {
		parts += "  [FOLLOW]"
	}
	if m.statusLabel != "" {
		parts += "  [" + m.statusLabel + "]"
	}
	if label := m.filterMode.FilterLabel(); label != "" {
		parts += "  [filter: " + label + "]"
	}
	return style.Width(width).Render(parts)
}

// renderSplitView renders the left and right panes side by side with a divider.
func (m Model) renderSplitView() string {
	halfW := m.width
	rightW := m.splitPane.width
	divStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

	vpHeight := m.viewport.Height
	divLines := make([]string, vpHeight)
	for i := range divLines {
		divLines[i] = divStyle.Render("│")
	}
	divider := strings.Join(divLines, "\n")

	// Left content.
	var leftContent string
	if m.statsMode {
		leftContent = lipgloss.NewStyle().Width(halfW).Height(vpHeight).Render(m.renderStats())
	} else {
		leftContent = lipgloss.NewStyle().Width(halfW).Height(vpHeight).Render(m.viewport.View())
	}

	// Right content.
	var rightContent string
	if m.splitPane.statsMode {
		rightContent = lipgloss.NewStyle().Width(rightW).Height(vpHeight).Render(m.splitPane.renderStats())
	} else {
		rightContent = lipgloss.NewStyle().Width(rightW).Height(vpHeight).Render(m.splitPane.viewport.View())
	}

	content := lipgloss.JoinHorizontal(lipgloss.Top, leftContent, divider, rightContent)

	// Footer row: two half-width footers separated by the divider character.
	leftFooter := m.renderFooterPadded(m.activePaneLeft, halfW)
	rightFooter := m.splitPane.renderFooterPadded(!m.activePaneLeft, rightW)
	footer := leftFooter + divStyle.Render("│") + rightFooter

	return lipgloss.JoinVertical(lipgloss.Left, content, footer)
}

// renderSelectorOverlay renders a full-screen session picker overlay.
func (m Model) renderSelectorOverlay() string {
	header := styleOverlayHeader
	dim := styleOverlayDim
	selected := styleOverlaySelected

	var sb strings.Builder
	sb.WriteString(header.Render("  Select session for split pane") + "\n")
	sb.WriteString("\n")
	for i, s := range m.cfg.AllSessions {
		label := fmt.Sprintf("  %s  %s  %d msgs", s.ShortID, s.ModTime.Format("01-02 15:04"), s.MessageCount)
		if s.Active {
			label += "  (active)"
		}
		if i == m.selectorIdx {
			sb.WriteString(selected.Render(label) + "\n")
		} else {
			sb.WriteString(label + "\n")
		}
	}
	sb.WriteString("\n")
	sb.WriteString(dim.Render("  Enter:open  Esc:cancel  j/k:navigate"))
	return sb.String()
}

// closeSplit closes the split pane, stops the watcher, and restores the left
// pane to full width.
func (m *Model) closeSplit() {
	if m.splitWatcher != nil {
		m.splitWatcher.Close()
		m.splitWatcher = nil
	}
	m.splitParser = nil
	m.splitPane = nil
	m.activePaneLeft = true
	// Restore left pane to the full terminal width.
	m.width = m.cfg.Width
	m.viewport.Width = m.cfg.Width
	m.toolRenderCache = make(map[string]string)
	m.refreshViewport()
}

// renderMessageBlocks renders a single message's blocks into content + lineMap slice.
func (m *Model) renderMessageBlocks(msg session.Message) (content string, lineMap []string) {
	var sb strings.Builder
	add := func(rendered string, toolID string) {
		sb.WriteString(rendered)
		n := strings.Count(rendered, "\n")
		for i := 0; i < n; i++ {
			lineMap = append(lineMap, toolID)
		}
	}
	var lastFocusStyle *lipgloss.Style
	for blockIdx, block := range msg.Blocks {
		if !shouldRenderBlock(m.filterMode, msg, block) {
			continue
		}
		lastFocusStyle = nil
		switch b := block.(type) {
		case session.TextBlock:
			textID := fmt.Sprintf("%s-%d", msg.UUID, blockIdx)
			var rendered string
			if msg.Role == session.RoleUser {
				// UserText already renders at width-1 (bgWidth = width-1), so pass m.width as-is.
				rendered = render.UserText(b.Text, m.width) + "\n"
			} else {
				rendered = render.AssistantText(b.Text, m.width-1) + "\n"
			}
			if textID == m.focusedID {
				s := lipgloss.NewStyle().Foreground(lipgloss.Color("246"))
				lastFocusStyle = &s
				rendered = m.applyFocusBorder(rendered, s)
			} else {
				rendered = padLines(rendered, m.width)
			}
			add(rendered, textID)
		case session.ToolCall:
			if b.Name == "Skill" {
				break // SkillBlock in the user message already represents this
			}
			var rendered string
			expanded := m.expandedTools[b.ID]
			fullExpand := m.fullExpandTools[b.ID]

			// For Agent with SubSession, render header + sub-session blocks separately
			// so each sub-session block gets its own ID in lineMap.
			if b.Name == "Agent" && b.SubSession != nil && expanded {
				parentColor := render.AgentBorderColor(b)
				parentStyle := lipgloss.NewStyle().Foreground(parentColor)

				// Check if focus is within this Agent block (header or any child).
				focusInAgent := m.focusedID == b.ID
				if !focusInAgent {
					prefix := fmt.Sprintf("sub:%s:", b.SubSession.ShortID)
					focusInAgent = strings.HasPrefix(m.focusedID, prefix)
				}

				header := render.ToolLine(b, m.width-1, m.cfg.SessionInfo.RootDir()) + "\n"
				if focusInAgent {
					lastFocusStyle = &parentStyle
					header = m.applyFocusBorder(header, parentStyle)
				} else {
					header = padLines(header, m.width)
				}
				add(header, b.ID)

				// Render each sub-session message with its own lineMap IDs.
				// Build a translated ExpandedTools map: sub:shortID:rawID -> rawID lookup
				childExpanded := make(map[string]bool)
				for k, v := range m.expandedTools {
					childExpanded[k] = v
				}

				childOpts := render.Options{
					Width:         m.width - 1 - render.IndentWidth,
					ExpandedTools: childExpanded,
					RootDir:       m.cfg.SessionInfo.RootDir(),
					Depth:         1,
				}
				for _, childMsg := range b.SubSession.Messages {
					for childBI, childBlock := range childMsg.Blocks {
						var childID string
						switch cb := childBlock.(type) {
						case session.TextBlock:
							childID = fmt.Sprintf("sub:%s:%s-%d", b.SubSession.ShortID, childMsg.UUID, childBI)
						case session.ToolCall:
							childID = fmt.Sprintf("sub:%s:%s", b.SubSession.ShortID, cb.ID)
							// Sync expand state: if sub:X:rawID is expanded, also expand rawID
							if m.expandedTools[childID] {
								childExpanded[cb.ID] = true
							}
						case session.SkillBlock:
							childID = fmt.Sprintf("sub:%s:%s", b.SubSession.ShortID, cb.ID)
							if m.expandedTools[childID] {
								childExpanded[cb.ID] = true
							}
						default:
							childID = b.ID // fallback
						}
						childRendered := render.Message(
							session.Message{UUID: childMsg.UUID, Role: childMsg.Role, Blocks: []session.Block{childBlock}},
							childOpts,
						)
						if childRendered != "" {
							if childID == m.focusedID {
								var focusColor lipgloss.Color
								switch cb := childBlock.(type) {
								case session.ToolCall:
									switch {
									case cb.Result == nil:
										focusColor = "246"
									case cb.Result.IsError:
										focusColor = "174"
									default:
										focusColor = "114"
									}
								default:
									focusColor = "246"
								}
								s := lipgloss.NewStyle().Foreground(focusColor)
								lastFocusStyle = &s
								childRendered = m.applyFocusBorder(childRendered, s)
							} else {
								childRendered = padLines(childRendered, m.width-render.IndentWidth)
							}
							// Parent ▌ only when focus is within the Agent block.
							if focusInAgent {
								childRendered = render.IndentBlock(childRendered, 1, parentColor)
							} else {
								childRendered = padLines(childRendered, m.width)
							}
							add(childRendered, childID)
						}
					}
				}
				// "⎿ Result" label after sub-session, at parent level.
				if b.Result != nil {
					dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
					label := "  " + dimStyle.Render("⎿") + "  " + dimStyle.Render("Result") + "\n"
					if focusInAgent {
						label = m.applyFocusBorder(label, parentStyle)
					} else {
						label = padLines(label, m.width)
					}
					add(label, "")
				}
				// Ensure token usage line uses parent color, not child's.
				if focusInAgent {
					lastFocusStyle = &parentStyle
				}
				continue // skip the normal focus/add below
			} else {
				cacheKey := toolCacheKey(b, expanded, fullExpand, m.width)
				if cached, ok := m.toolRenderCache[cacheKey]; ok {
					rendered = cached
				} else {
					rootDir := m.cfg.SessionInfo.RootDir()
					if expanded {
						maxLines := expandedMaxLines
						if fullExpand {
							maxLines = 0
						}
						rendered = render.ToolExpanded(b, m.width-1, rootDir, maxLines) + "\n"
					} else {
						rendered = render.ToolCollapsedPreview(b, m.width-1, rootDir) + "\n"
					}
					m.toolRenderCache[cacheKey] = rendered
				}
			}
			if b.ID == m.focusedID {
				var bulletColor lipgloss.Color
				switch {
				case b.Result == nil:
					bulletColor = "246" // pending gray
				case b.Result.IsError:
					bulletColor = "174" // error red
				default:
					bulletColor = "114" // ok green
				}
				s := lipgloss.NewStyle().Foreground(bulletColor)
				lastFocusStyle = &s
				rendered = m.applyFocusBorder(rendered, s)
			} else {
				rendered = padLines(rendered, m.width)
			}
			add(rendered, b.ID)
		case session.SkillBlock:
			var rendered string
			if m.expandedTools[b.ID] {
				rendered = render.SkillExpanded(b, m.width-1) + "\n"
			} else {
				rendered = render.SkillCollapsedPreview(b) + "\n"
			}
			if b.ID == m.focusedID {
				s := lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
				lastFocusStyle = &s
				rendered = m.applyFocusBorder(rendered, s)
			} else {
				rendered = padLines(rendered, m.width)
			}
			add(rendered, b.ID)
		case session.InterruptBlock:
			rendered := render.InterruptLine(b) + "\n"
			if b.ID == m.focusedID {
				s := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
				lastFocusStyle = &s
				rendered = m.applyFocusBorder(rendered, s)
			} else {
				rendered = padLines(rendered, m.width)
			}
			add(rendered, b.ID)
		case session.CommandBlock:
			rendered := render.CommandLine(b, m.width) + "\n"
			if b.ID == m.focusedID {
				s := lipgloss.NewStyle().Foreground(lipgloss.Color("246"))
				lastFocusStyle = &s
				rendered = m.applyFocusBorder(rendered, s)
			} else {
				rendered = padLines(rendered, m.width)
			}
			add(rendered, b.ID)
		}
	}
	// Append per-turn token usage for assistant messages.
	// The usage line inherits the focus border color from the last block in the message.
	if msg.Role == session.RoleAssistant {
		if line := render.TokenUsageLine(msg.Usage); line != "" {
			usageID := fmt.Sprintf("%s-usage", msg.UUID)
			rendered := line + "\n"
			if lastFocusStyle != nil {
				rendered = m.applyFocusBorder(rendered, *lastFocusStyle)
			} else {
				rendered = padLines(rendered, m.width)
			}
			add(rendered, usageID)
		}
	}
	return sb.String(), lineMap
}

func (m *Model) refreshViewport() {
	var sb strings.Builder
	var lineMap []string

	// Lazy loading: only render messages starting from renderOffset.
	// This bounds the initial render cost for large sessions.
	start := m.renderOffset
	if start < 0 {
		start = 0
	}
	if start > len(m.messages) {
		start = len(m.messages)
	}

	// Prepend a banner when older messages are deferred.
	if start > 0 {
		banner := fmt.Sprintf("  [ %d earlier messages — scroll up to load ]", start)
		bannerLine := lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Render(banner)
		sb.WriteString(bannerLine + "\n")
		lineMap = append(lineMap, "") // blank marker for separator
	}

	first := true
	for _, msg := range m.messages[start:] {
		c, lines := m.renderMessageBlocks(msg)
		if c == "" {
			continue // skip messages with no renderable blocks (e.g. thinking-only)
		}
		if !first {
			// Use a full-width blank line so Bubble Tea's in-place renderer
			// overwrites any stale content from a previous frame when scrolling.
			sb.WriteString(strings.Repeat(" ", m.width) + "\n")
			lineMap = append(lineMap, "")
		}
		first = false
		sb.WriteString(c)
		lineMap = append(lineMap, lines...)
	}

	m.content = sb.String()
	m.lineMap = lineMap
	m.setViewportContent()
}

// maybeLoadMore checks whether the viewport is near the top of the rendered
// window and, if so, expands the render window backward by lazyLoadChunk messages.
// Returns true if new content was prepended.
func (m *Model) maybeLoadMore() bool {
	if m.renderOffset <= 0 {
		return false // already rendering from the beginning
	}
	// Load more when the viewport is within 5 lines of the top of rendered content.
	if m.viewport.YOffset > 5 {
		return false
	}
	prevOffset := m.renderOffset
	m.renderOffset -= lazyLoadChunk
	if m.renderOffset < 0 {
		m.renderOffset = 0
	}
	// Rebuild content and adjust viewport offset to keep the same visual position.
	prevLineCount := len(m.lineMap)
	m.refreshViewport()
	newLineCount := len(m.lineMap)
	added := newLineCount - prevLineCount
	if added > 0 {
		m.viewport.SetYOffset(m.viewport.YOffset + added)
		// Adjust cursorLine to account for prepended lines.
		m.cursorLine += added
	}
	_ = prevOffset
	return true
}

// padLines prepends a leading space and pads each line to exactly width visual
// columns. The leading space mirrors the ▌ column used by applyFocusBorder so
// all lines share a consistent first-column indicator. rendered must end with "\n".
func padLines(rendered string, width int) string {
	if width <= 0 {
		return rendered
	}
	content := rendered[:len(rendered)-1] // strip trailing \n
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		line = " " + line // leading space matching ▌ column
		if w := lipgloss.Width(line); w < width {
			line += strings.Repeat(" ", width-w)
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n") + "\n"
}

// applyFocusBorder prefixes each content line of rendered with a colored ▌ marker,
// padding content to m.width-1 first so the total visual width equals m.width.
// markerStyle controls the color of ▌ and should match the block's bullet color.
// rendered must end with "\n" (as all block renders do).
func (m *Model) applyFocusBorder(rendered string, markerStyle lipgloss.Style) string {
	marker := markerStyle.Render("▌")
	contentWidth := m.width - 1
	content := rendered[:len(rendered)-1] // strip trailing \n
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if contentWidth > 0 {
			if w := lipgloss.Width(line); w < contentWidth {
				line += strings.Repeat(" ", contentWidth-w)
			}
		}
		lines[i] = marker + line
	}
	return strings.Join(lines, "\n") + "\n"
}

// visualHighlight is the style used to highlight visually selected lines.
var visualHighlight = lipgloss.NewStyle().Background(lipgloss.Color("237"))

// setViewportContent sets the viewport content from m.content with search highlights,
// visual selection highlights, and cursor highlight applied.
func (m *Model) setViewportContent() {
	lines := strings.Split(m.content, "\n")

	// Apply visual selection highlight.
	if m.visualMode != VisualNone {
		selStart, selEnd := m.visualStartLine, m.visualEndLine
		if selStart > selEnd {
			selStart, selEnd = selEnd, selStart
		}
		for i := selStart; i <= selEnd && i < len(lines); i++ {
			lines[i] = visualHighlight.Render(ansiStrip(lines[i]))
		}
	}

	// Apply search highlights before cursor highlight.
	if m.searchQuery != "" {
		for i, line := range lines {
			currentCol := -1
			if m.searchIdx >= 0 && m.searchIdx < len(m.searchMatches) &&
				m.searchMatches[m.searchIdx].line == i {
				currentCol = m.searchMatches[m.searchIdx].col
			}
			lines[i] = highlightSearchInLine(line, m.searchQuery, currentCol)
		}
	}
	// Only show text cursor in text mode; block mode highlights the entire block via focus border.
	if m.textMode && m.cursorLine >= 0 && m.cursorLine < len(lines) {
		lines[m.cursorLine] = insertCursorAt(lines[m.cursorLine], m.cursorCol)
	}
	m.viewport.SetContent(strings.Join(lines, "\n"))
}

// insertCursorAt wraps the character at visual column col with a yellow
// background cursor highlight. ANSI CSI sequences are skipped when counting
// visual columns. The active background color before the cursor position is
// tracked and restored after the cursor character so surrounding styles are
// preserved (e.g. user-prompt background color).
func insertCursorAt(s string, col int) string {
	var out strings.Builder
	visual := 0
	inserted := false
	activeBg := "\x1b[49m" // default: no explicit background

	walkCSI(s, func(seq string) {
		// Track active background only for SGR sequences (...m).
		if len(seq) > 0 && seq[len(seq)-1] == 'm' {
			activeBg = trackBg(activeBg, seq, seq[2:len(seq)-1])
		}
		out.WriteString(seq)
	}, func(r rune) {
		if visual == col && !inserted {
			out.WriteString("\x1b[7m") // reverse video cursor
			out.WriteRune(r)
			out.WriteString("\x1b[27m") // reverse off
			out.WriteString(activeBg)   // restore bg
			inserted = true
		} else {
			out.WriteRune(r)
		}
		visual++
	})
	if !inserted {
		out.WriteString("\x1b[7m \x1b[27m\x1b[49m")
	}
	return out.String()
}

// trackBg returns the updated active-background ANSI sequence after seeing seq.
// inner is the content between "\x1b[" and "m" in seq.
func trackBg(current, seq, inner string) string {
	switch inner {
	case "", "0":
		return "\x1b[49m" // full SGR reset → default bg
	case "49":
		return "\x1b[49m" // explicit bg reset
	}
	// 256-color or 24-bit bg: \x1b[48;5;Nm or \x1b[48;2;R;G;Bm
	if len(inner) >= 3 && inner[:3] == "48;" {
		return seq
	}
	// Standard bg colors: 40-47 (normal) or 100-107 (bright) — single number only
	n := 0
	onlyDigits := true
	for _, ch := range inner {
		if ch >= '0' && ch <= '9' {
			n = n*10 + int(ch-'0')
		} else {
			onlyDigits = false
			break
		}
	}
	if onlyDigits && ((n >= 40 && n <= 47) || (n >= 100 && n <= 107)) {
		return seq
	}
	return current
}

// focusedIndex returns the index of current in ids, or -1 if not found.
// Tab (FocusNext) uses -1 as the sentinel so (-1+1)%N = 0 starts at the first block.
func focusedIndex(ids []string, current string) int {
	for i, id := range ids {
		if id == current {
			return i
		}
	}
	return -1
}

// blockOrder returns the IDs of all focusable blocks in document order,
// including text blocks (which use synthetic IDs).
func (m *Model) blockOrder() []string {
	var ids []string
	for _, msg := range m.messages {
		for blockIdx, block := range msg.Blocks {
			var id string
			switch b := block.(type) {
			case session.TextBlock:
				_ = b
				id = fmt.Sprintf("%s-%d", msg.UUID, blockIdx)
			case session.ToolCall:
				if b.Name != "Skill" {
					id = b.ID
				}
				// Include sub-session blocks when expanded
				if b.Name == "Agent" && b.SubSession != nil && m.expandedTools[b.ID] {
					ids = append(ids, id)
					for _, subMsg := range b.SubSession.Messages {
						for subBI, subBlock := range subMsg.Blocks {
							var subID string
							switch sb := subBlock.(type) {
							case session.TextBlock:
								_ = sb
								subID = fmt.Sprintf("sub:%s:%s-%d", b.SubSession.ShortID, subMsg.UUID, subBI)
							case session.ToolCall:
								subID = fmt.Sprintf("sub:%s:%s", b.SubSession.ShortID, sb.ID)
							case session.SkillBlock:
								subID = fmt.Sprintf("sub:%s:%s", b.SubSession.ShortID, sb.ID)
							}
							if subID != "" {
								ids = append(ids, subID)
							}
						}
					}
					id = "" // already added
				}
			case session.SkillBlock:
				id = b.ID
			case session.InterruptBlock:
				id = b.ID
			}
			if id != "" {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// scrollToBlock scrolls the viewport to show the first line of the given block
// if it is not currently visible.
func (m *Model) scrollToBlock(id string) {
	for i, v := range m.lineMap {
		if v == id {
			if i < m.viewport.YOffset || i >= m.viewport.YOffset+m.viewport.Height {
				m.viewport.SetYOffset(i)
			}
			return
		}
	}
}

// clampFocusToViewport moves the focused block to a visible block in the viewport.
// When preferLast is true, it picks the last visible block (used when the focused
// block scrolled off below); otherwise it picks the first visible block.
func (m *Model) clampFocusToViewport(preferLast bool) {
	top := m.viewport.YOffset
	bottom := top + m.viewport.Height - 1
	var found string
	for _, id := range m.blockOrder() {
		lo, hi := m.blockLineRange(id)
		if hi >= top && lo <= bottom {
			if !preferLast {
				m.focusedID = id
				m.moveCursorToBlock(id)
				m.refreshViewport()
				return
			}
			found = id
		}
	}
	if found != "" {
		m.focusedID = found
		m.moveCursorToBlock(found)
		m.refreshViewport()
	}
}

// moveCursorToBlock moves cursorLine/cursorCol to the first line of the given block.
func (m *Model) moveCursorToBlock(id string) {
	for i, v := range m.lineMap {
		if v == id {
			m.cursorLine = i
			// Sub-session blocks have parent ▌ + focus ▌ prefix; offset cursor past them.
			if strings.HasPrefix(id, "sub:") {
				m.cursorCol = 1 + render.IndentWidth // past parent ▌
			} else {
				m.cursorCol = 1
			}
			return
		}
	}
}

// blockLineRange returns the first and last line indices in lineMap belonging to
// the given block ID. Returns (0, -1) if the block is not found.
func (m *Model) blockLineRange(id string) (lo, hi int) {
	lo = -1
	hi = -1
	for i, v := range m.lineMap {
		if v == id {
			if lo == -1 {
				lo = i
			}
			hi = i
		}
	}
	if lo == -1 {
		return 0, -1
	}
	return lo, hi
}

// findToolCallSubSession returns the SubSession for a tool call ID, or nil.
func (m *Model) findToolCallSubSession(id string) *session.SubSession {
	for _, msg := range m.messages {
		for _, block := range msg.Blocks {
			if tc, ok := block.(session.ToolCall); ok && tc.ID == id {
				return tc.SubSession
			}
		}
	}
	return nil
}

// loadSubSession parses a sub-agent session file and attaches it to the
// ToolCall with the given ID in m.messages.
func (m *Model) loadSubSession(toolID, path string) {
	for mi := range m.messages {
		for bi := range m.messages[mi].Blocks {
			tc, ok := m.messages[mi].Blocks[bi].(session.ToolCall)
			if !ok || tc.ID != toolID || tc.SubSession != nil {
				continue
			}
			msgs, err := session.ParseAllFromPath(path)
			if err != nil {
				return
			}
			// Extract agentId from filename: "agent-<agentId>.jsonl"
			stem := strings.TrimSuffix(filepath.Base(path), ".jsonl")
			agentID := strings.TrimPrefix(stem, "agent-")
			shortID := agentID
			if len(shortID) > 7 {
				shortID = shortID[:7]
			}
			meta := session.ReadSubAgentMeta(path)
			tc.SubSession = &session.SubSession{
				Path:        path,
				ShortID:     shortID,
				AgentType:   meta.AgentType,
				Description: meta.Description,
				Messages:    msgs,
			}
			m.messages[mi].Blocks[bi] = tc
			return
		}
	}
}

func (m *Model) toggleExpand(id string) {
	if id == "" {
		return
	}
	nowExpanded := !m.expandedTools[id]
	savedOffset := m.viewport.YOffset
	m.expandedTools[id] = nowExpanded

	// Lazy-load sub-agent session on first expand of an Agent ToolCall.
	if nowExpanded {
		if m.subAgentIndex != nil {
			if childPath, ok := m.subAgentIndex[id]; ok {
				m.loadSubSession(id, childPath)
			}
		}
		// If not found, rebuild the index (handles live-tailed Agent calls).
		if m.findToolCallSubSession(id) == nil && m.cfg.SessionInfo.Path != "" {
			if idx, err := session.BuildSubAgentIndex(m.cfg.SessionInfo.Path); err == nil {
				m.subAgentIndex = idx
				if childPath, ok := idx[id]; ok {
					m.loadSubSession(id, childPath)
				}
			}
		}
	}

	m.refreshViewport()
	if m.searchQuery != "" {
		m.computeSearchMatches()
		m.setViewportContent()
	}

	// Find first line of this block in the updated lineMap.
	toolFirstLine := -1
	for i, v := range m.lineMap {
		if v == id {
			toolFirstLine = i
			break
		}
	}

	if nowExpanded && toolFirstLine >= 0 {
		// Expanded: keep the block at its current viewport row so content grows downward.
		if toolFirstLine < savedOffset {
			m.viewport.SetYOffset(toolFirstLine)
		} else {
			m.viewport.SetYOffset(savedOffset)
		}
		m.cursorLine = toolFirstLine
		m.cursorCol = 1
	} else {
		// Collapsed: content above toolFirstLine is unchanged, so savedOffset is
		// valid as-is when the user was above the block. If they scrolled into the
		// expanded content (savedOffset > toolFirstLine), snap to the block's first
		// line since that expanded content no longer exists.
		restoreOffset := savedOffset
		if toolFirstLine >= 0 && restoreOffset > toolFirstLine {
			restoreOffset = toolFirstLine
		}
		// Clamp to valid range.
		maxOffset := len(m.lineMap) - m.viewport.Height
		if maxOffset < 0 {
			maxOffset = 0
		}
		if restoreOffset > maxOffset {
			restoreOffset = maxOffset
		}
		m.viewport.SetYOffset(restoreOffset)
	}
}

// visualSelectionText returns the ANSI-stripped text of the visually selected lines.
// The selection spans from min(visualStartLine, visualEndLine) to max(...) inclusive.
func (m *Model) visualSelectionText() string {
	if m.visualMode == VisualNone {
		return ""
	}
	start, end := m.visualStartLine, m.visualEndLine
	if start > end {
		start, end = end, start
	}
	// Extract the raw content lines from m.content.
	allLines := strings.Split(m.content, "\n")
	var selected []string
	for i := start; i <= end && i < len(allLines); i++ {
		selected = append(selected, ansiStrip(allLines[i]))
	}
	return strings.Join(selected, "\n")
}

// focusedBlockText returns the raw (ANSI-stripped) text content of the focused block,
// or "" if nothing is focused. For ToolCalls it returns the result content when
// available, falling back to the raw JSON input.
func (m *Model) focusedBlockText() string {
	if m.focusedID == "" {
		return ""
	}
	for _, msg := range m.messages {
		for blockIdx, block := range msg.Blocks {
			switch b := block.(type) {
			case session.TextBlock:
				// TextBlock IDs are synthesised as "<uuid>-<blockIdx>" (see renderMessageBlocks).
				if fmt.Sprintf("%s-%d", msg.UUID, blockIdx) == m.focusedID {
					return ansiStrip(b.Text)
				}
			case session.ToolCall:
				if b.ID == m.focusedID {
					if b.Result != nil {
						return ansiStrip(b.Result.Content)
					}
					return string(b.Input)
				}
			case session.CommandBlock:
				if b.ID == m.focusedID {
					return b.Name
				}
			case session.InterruptBlock:
				if b.ID == m.focusedID {
					return b.Text
				}
			case session.SkillBlock:
				if b.ID == m.focusedID {
					return ansiStrip(b.Content)
				}
			}
		}
	}
	return ""
}

// copyToClipboard writes text to the system clipboard.
// On macOS it uses pbcopy; on Linux it falls back to xclip or xsel.
func copyToClipboard(text string) error {
	var cmd *exec.Cmd
	for _, name := range []string{"pbcopy", "xclip", "xsel"} {
		if _, err := exec.LookPath(name); err == nil {
			switch name {
			case "xclip":
				cmd = exec.Command("xclip", "-selection", "clipboard")
			case "xsel":
				cmd = exec.Command("xsel", "--clipboard", "--input")
			default:
				cmd = exec.Command(name)
			}
			break
		}
	}
	if cmd == nil {
		return fmt.Errorf("no clipboard command found")
	}
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

// renderStats builds the stats overlay showing token usage and tool call counts.
func (m *Model) renderStats() string {
	// Aggregate token usage across all messages.
	var totalContext, totalOut, totalCacheCreate, totalCacheRead int
	var firstTs, lastTs time.Time
	for _, msg := range m.messages {
		totalContext += msg.Usage.ContextTokens()
		totalOut += msg.Usage.OutputTokens
		totalCacheCreate += msg.Usage.CacheCreationTokens
		totalCacheRead += msg.Usage.CacheReadTokens
		if !msg.Timestamp.IsZero() {
			if firstTs.IsZero() || msg.Timestamp.Before(firstTs) {
				firstTs = msg.Timestamp
			}
			if msg.Timestamp.After(lastTs) {
				lastTs = msg.Timestamp
			}
		}
	}

	// Count tool calls by name.
	type toolStat struct {
		name   string
		calls  int
		errors int
	}
	toolIndex := map[string]int{}
	var tools []toolStat
	for _, msg := range m.messages {
		for _, block := range msg.Blocks {
			tc, ok := block.(session.ToolCall)
			if !ok {
				continue
			}
			idx, exists := toolIndex[tc.Name]
			if !exists {
				idx = len(tools)
				toolIndex[tc.Name] = idx
				tools = append(tools, toolStat{name: tc.Name})
			}
			tools[idx].calls++
			if tc.Result != nil && tc.Result.IsError {
				tools[idx].errors++
			}
		}
	}

	// Sort tools by call count descending.
	for i := 1; i < len(tools); i++ {
		for j := i; j > 0 && tools[j].calls > tools[j-1].calls; j-- {
			tools[j], tools[j-1] = tools[j-1], tools[j]
		}
	}

	fmtK := func(n int) string {
		if n >= 1000 {
			return fmt.Sprintf("%.1fk", float64(n)/1000)
		}
		return fmt.Sprintf("%d", n)
	}

	// Cost estimate using approximate Claude pricing (per million tokens).
	// Input (non-cached): $3/M, Output: $15/M, Cache write: $3.75/M, Cache read: $0.30/M
	// totalContext already includes cache tokens, so use per-message raw fields for cost.
	estimatedCost := float64(totalOut)*15.0/1e6 +
		float64(totalCacheCreate)*3.75/1e6 +
		float64(totalCacheRead)*0.30/1e6

	header := styleOverlayHeader
	dim := styleOverlayDim
	bold := lipgloss.NewStyle().Bold(true)
	errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("9"))

	var sb strings.Builder

	// Session duration.
	if !firstTs.IsZero() && !lastTs.IsZero() {
		sb.WriteString(header.Render("  Session") + "\n")
		dur := lastTs.Sub(firstTs)
		h := int(dur.Hours())
		m2 := int(dur.Minutes()) % 60
		s := int(dur.Seconds()) % 60
		var durStr string
		switch {
		case h > 0:
			durStr = fmt.Sprintf("%dh %dm %ds", h, m2, s)
		case m2 > 0:
			durStr = fmt.Sprintf("%dm %ds", m2, s)
		default:
			durStr = fmt.Sprintf("%ds", s)
		}
		fmt.Fprintf(&sb, "  Duration:       %s\n", bold.Render(durStr))
		sb.WriteString("\n")
	}

	sb.WriteString(header.Render("  Token Usage") + "\n")
	fmt.Fprintf(&sb, "  Context:        %s\n", bold.Render(fmtK(totalContext)))
	fmt.Fprintf(&sb, "  Output:         %s\n", bold.Render(fmtK(totalOut)))
	if totalCacheCreate > 0 {
		fmt.Fprintf(&sb, "  Cache written:  %s\n", dim.Render(fmtK(totalCacheCreate)))
	}
	if totalCacheRead > 0 {
		fmt.Fprintf(&sb, "  Cache read:     %s\n", dim.Render(fmtK(totalCacheRead)))
	}
	if estimatedCost > 0 {
		var costStr string
		if estimatedCost < 0.01 {
			costStr = "< $0.01"
		} else {
			costStr = fmt.Sprintf("~$%.2f", estimatedCost)
		}
		fmt.Fprintf(&sb, "  Est. cost:      %s\n", dim.Render(costStr))
	}
	sb.WriteString("\n")

	sb.WriteString(header.Render("  Tool Usage") + "\n")
	if len(tools) == 0 {
		sb.WriteString(dim.Render("  (no tool calls)") + "\n")
	}
	totalCalls := 0
	totalErrors := 0
	for _, t := range tools {
		totalCalls += t.calls
		totalErrors += t.errors
		line := fmt.Sprintf("  %-20s %3d calls", t.name, t.calls)
		if t.errors > 0 {
			errPct := 100 * t.errors / t.calls
			errInfo := fmt.Sprintf("  %d/%d failed (%d%%)", t.errors, t.calls, errPct)
			sb.WriteString(line + errStyle.Render(errInfo) + "\n")
		} else {
			sb.WriteString(line + "\n")
		}
	}
	if len(tools) > 0 {
		line := fmt.Sprintf("  %-20s %3d calls", "Total", totalCalls)
		if totalErrors > 0 {
			errPct := 100 * totalErrors / totalCalls
			line += errStyle.Render(fmt.Sprintf("  %d/%d failed (%d%%)", totalErrors, totalCalls, errPct))
		}
		sb.WriteString(line + "\n")
	}
	sb.WriteString("\n")
	sb.WriteString(dim.Render("  i or Esc: close"))

	// Pad to fill the viewport height.
	lines := strings.Count(sb.String(), "\n")
	for lines < m.viewport.Height {
		sb.WriteString("\n")
		lines++
	}
	return sb.String()
}
