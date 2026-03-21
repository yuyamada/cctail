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
}

// Model is the Bubble Tea model for the main viewport.
type Model struct {
	cfg           Config
	messages      []session.Message
	content       string // cached rendered viewport content
	lineMap       []string
	expandedTools map[string]bool
	followMode    bool
	statusLabel   string
	viewport      viewport.Model
	keys          KeyMap
	width         int
	height        int
	switchSession bool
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

// LoadMessages bulk-loads messages with a single viewport refresh (O(N))
// and scrolls to the bottom so the most recent content is visible on startup.
func (m *Model) LoadMessages(msgs []session.Message) {
	m.messages = msgs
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
		m.content += "\n"
		m.lineMap = append(m.lineMap, "")
	}
	m.content += c
	m.lineMap = append(m.lineMap, lines...)
	m.viewport.SetContent(m.content)
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.viewport.Width = msg.Width
		m.viewport.Height = msg.Height - 2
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

	case InterruptMsg:
		if len(m.messages) > 0 {
			last := len(m.messages) - 1
			m.messages[last].Blocks = append(m.messages[last].Blocks, msg.Block)
		}
		m.refreshViewport()

	case StatusMsg:
		m.statusLabel = msg.Label

	case tea.MouseMsg:
		if msg.Type == tea.MouseLeft {
			absLine := m.viewport.YOffset + msg.Y
			if absLine >= 0 && absLine < len(m.lineMap) {
				m.toggleExpand(m.lineMap[absLine])
			}
			return m, nil // left click fully handled; don't forward to viewport
		}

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
	footer := m.renderFooter()
	return lipgloss.JoinVertical(lipgloss.Left, m.viewport.View(), footer)
}

func (m Model) renderFooter() string {
	sid := m.cfg.SessionInfo.ShortID
	parts := "  [" + sid + "]  j/k:scroll  click:expand  f:follow  s:session  q:quit"
	if m.followMode {
		parts += "  [FOLLOW]"
	}
	if m.statusLabel != "" {
		parts += "  [" + m.statusLabel + "]"
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Render(parts)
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
	for _, block := range msg.Blocks {
		switch b := block.(type) {
		case session.TextBlock:
			if msg.Role == session.RoleUser {
				add(render.UserText(b.Text, m.width)+"\n", "")
			} else {
				add(render.AssistantText(b.Text, m.width)+"\n", "")
			}
		case session.ToolCall:
			if b.Name == "Skill" {
				break // SkillBlock in the user message already represents this
			}
			var rendered string
			if m.expandedTools[b.ID] {
				rendered = render.ToolExpanded(b, m.width) + "\n"
			} else {
				rendered = render.ToolLine(b, m.width) + "\n"
			}
			add(rendered, b.ID)
		case session.SkillBlock:
			var rendered string
			if m.expandedTools[b.ID] {
				rendered = render.SkillExpanded(b) + "\n"
			} else {
				rendered = render.SkillLine(b) + "\n"
			}
			add(rendered, b.ID)
		case session.InterruptBlock:
			var rendered string
			if m.expandedTools[b.ID] {
				rendered = render.InterruptExpanded(b) + "\n"
			} else {
				rendered = render.InterruptLine(b) + "\n"
			}
			add(rendered, b.ID)
		}
	}
	return sb.String(), lineMap
}

func (m *Model) refreshViewport() {
	var sb strings.Builder
	var lineMap []string

	first := true
	for _, msg := range m.messages {
		c, lines := m.renderMessageBlocks(msg)
		if c == "" {
			continue // skip messages with no renderable blocks (e.g. thinking-only)
		}
		if !first {
			sb.WriteString("\n")
			lineMap = append(lineMap, "")
		}
		first = false
		sb.WriteString(c)
		lineMap = append(lineMap, lines...)
	}

	m.content = sb.String()
	m.lineMap = lineMap
	m.viewport.SetContent(m.content)
}

func (m *Model) toggleExpand(id string) {
	if id == "" {
		return
	}
	savedOffset := m.viewport.YOffset
	m.expandedTools[id] = !m.expandedTools[id]
	m.refreshViewport()
	m.viewport.SetYOffset(savedOffset)

	if m.followMode {
		m.viewport.GotoBottom()
		return
	}

	// Find first line of this tool call in lineMap
	toolFirstLine := -1
	for i, v := range m.lineMap {
		if v == id {
			toolFirstLine = i
			break
		}
	}
	if toolFirstLine >= 0 && toolFirstLine >= savedOffset+m.viewport.Height {
		m.viewport.SetYOffset(toolFirstLine)
	}
}
