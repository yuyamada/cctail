package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/yuyamada/cctail/render"
	"github.com/yuyamada/cctail/session"
)

// NewLineMsg carries a newly parsed message from the watcher.
type NewLineMsg struct {
	Message session.Message
}

// ToolResultMsg signals that an in-flight ToolCall has received its result.
// UpdatedToolCall contains the completed ToolCall with Result populated.
type ToolResultMsg struct {
	UpdatedToolCall session.ToolCall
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
}

// Model is the Bubble Tea model for the main viewport.
type Model struct {
	cfg           Config
	messages      []session.Message
	toolIndex     []toolRef
	focusedIdx    int
	expandedTools map[string]bool
	followMode    bool
	statusLabel   string
	viewport      viewport.Model
	keys          KeyMap
	width         int
	height        int
	switchSession bool
}

type toolRef struct {
	msgIdx   int
	blockIdx int
	id       string
}

// NewModel creates a Model with follow mode on and no messages.
func NewModel(cfg Config) Model {
	vp := viewport.New(cfg.Width, cfg.Height-3)
	return Model{
		cfg:           cfg,
		followMode:    true,
		focusedIdx:    -1,
		// expandedTools tracks which tool call IDs are currently expanded.
		// The map is intentionally shared across Model value copies (Bubble Tea's
		// single-threaded event loop ensures this is safe).
		expandedTools: make(map[string]bool),
		viewport:      vp,
		keys:          DefaultKeyMap(),
		width:         cfg.Width,
		height:        cfg.Height,
	}
}

// FollowMode reports whether follow mode is active.
func (m Model) FollowMode() bool { return m.followMode }

// SwitchSession reports whether the model quit via the 's' key (session switch).
func (m Model) SwitchSession() bool { return m.switchSession }

// FocusedToolID returns the ID of the currently focused ToolCall, or "".
func (m Model) FocusedToolID() string {
	if m.focusedIdx < 0 || m.focusedIdx >= len(m.toolIndex) {
		return ""
	}
	return m.toolIndex[m.focusedIdx].id
}

// IsToolExpanded reports whether the ToolCall with the given ID is expanded.
func (m Model) IsToolExpanded(id string) bool {
	return m.expandedTools[id]
}

// AddMessage appends a message and rebuilds the tool index.
func (m *Model) AddMessage(msg session.Message) {
	msgIdx := len(m.messages)
	m.messages = append(m.messages, msg)
	for bIdx, b := range msg.Blocks {
		if tc, ok := b.(session.ToolCall); ok {
			m.toolIndex = append(m.toolIndex, toolRef{msgIdx: msgIdx, blockIdx: bIdx, id: tc.ID})
		}
	}
	m.refreshViewport()
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.viewport.Width = msg.Width
		m.viewport.Height = msg.Height - 3
		m.refreshViewport()

	case NewLineMsg:
		m.AddMessage(msg.Message)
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

	case StatusMsg:
		m.statusLabel = msg.Label

	case tea.KeyMsg:
		switch {
		case msg.String() == "k" || msg.Type == tea.KeyUp:
			m.followMode = false
			m.viewport.LineUp(1)
		case msg.String() == "j" || msg.Type == tea.KeyDown:
			m.viewport.LineDown(1)
		case msg.String() == "g":
			m.viewport.GotoTop()
		case msg.String() == "G":
			m.viewport.GotoBottom()
			m.followMode = true
		case msg.String() == "f":
			m.followMode = !m.followMode
			if m.followMode {
				m.viewport.GotoBottom()
			}
		case msg.Type == tea.KeyTab:
			m.focusNext(1)
		case msg.String() == "shift+tab":
			m.focusNext(-1)
		case msg.Type == tea.KeyEnter:
			m.toggleExpand()
		case msg.String() == "s":
			m.switchSession = true
			return m, tea.Quit
		case msg.String() == "q" || msg.Type == tea.KeyCtrlC:
			return m, tea.Quit
		}
	}

	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

func (m Model) View() string {
	header := m.renderHeader()
	footer := m.renderFooter()
	return lipgloss.JoinVertical(lipgloss.Left, header, m.viewport.View(), footer)
}

func (m Model) renderHeader() string {
	sid := m.cfg.SessionInfo.ShortID
	project := m.cfg.SessionInfo.ProjectName
	if project == "" {
		project = sid
	}
	parts := " cctail  │  session: " + sid + "  │  " + project
	if m.followMode {
		parts += "  │  [FOLLOW]"
	}
	if m.statusLabel != "" {
		parts += "  │  [" + m.statusLabel + "]"
	}
	return lipgloss.NewStyle().Bold(true).Render(parts)
}

func (m Model) renderFooter() string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Render(
		"  j/k:scroll  Tab:next tool  Enter:expand  f:follow  s:session  q:quit",
	)
}

func (m *Model) refreshViewport() {
	focusedID := m.FocusedToolID()
	minimal := m.width < 40
	var sb strings.Builder
	for _, msg := range m.messages {
		opts := render.Options{
			Width:         m.width,
			Minimal:       minimal,
			FocusedTool:   focusedID,
			ExpandedTools: m.expandedTools,
		}
		sb.WriteString(render.Message(msg, opts))
		sb.WriteString("\n")
	}
	m.viewport.SetContent(sb.String())
}

func (m *Model) focusNext(dir int) {
	if len(m.toolIndex) == 0 {
		return
	}
	if m.focusedIdx < 0 {
		if dir > 0 {
			m.focusedIdx = 0
		} else {
			m.focusedIdx = len(m.toolIndex) - 1
		}
	} else {
		m.focusedIdx = (m.focusedIdx + dir + len(m.toolIndex)) % len(m.toolIndex)
	}
	m.refreshViewport()
}

func (m *Model) toggleExpand() {
	if m.focusedIdx < 0 || m.focusedIdx >= len(m.toolIndex) {
		return
	}
	id := m.toolIndex[m.focusedIdx].id
	m.expandedTools[id] = !m.expandedTools[id]
	m.refreshViewport()
	// If we just expanded (not collapsed) and the viewport is not in follow mode,
	// scroll down a few lines to help show the expanded output.
	if m.expandedTools[id] && !m.followMode {
		m.viewport.LineDown(8)
	}
}
