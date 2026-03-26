package session

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"
)

// Role identifies whether a message came from the user or the assistant.
type Role int

const (
	RoleUser Role = iota
	RoleAssistant
)

func (r Role) String() string {
	if r == RoleUser {
		return "User"
	}
	return "Assistant"
}

// Block is a single content item within a message.
type Block interface {
	blockType() string
}

// TextBlock holds a plain text segment.
type TextBlock struct {
	Text string
}

func (t TextBlock) blockType() string { return "text" }

// ToolCall pairs a tool_use with its (possibly pending) tool_result.
// Result is nil when the tool call is in-flight.
type ToolCall struct {
	ID         string
	Name       string
	Input      json.RawMessage
	Result     *ToolResult // nil = in-flight
	SubSession *SubSession // non-nil when a linked sub-agent session exists
}

func (t ToolCall) blockType() string { return "tool_call" }

// ToolResult holds the output of a completed tool call.
type ToolResult struct {
	Content string
	IsError bool
}

// SubSession holds a lazily-parsed sub-agent session linked via agent_progress.
type SubSession struct {
	Path        string    // full path to the .jsonl file
	ShortID     string    // first 7 chars of the agentId
	AgentType   string    // from .meta.json (e.g. "feature-dev:code-explorer")
	Description string    // from .meta.json
	Messages    []Message // parsed messages (populated on first expand)
}

// Usage holds token consumption for a single assistant turn.
type Usage struct {
	InputTokens         int
	OutputTokens        int
	CacheCreationTokens int
	CacheReadTokens     int
}

// Total returns the sum of input and output tokens.
func (u Usage) Total() int { return u.InputTokens + u.OutputTokens }

// ContextTokens returns the total input context size including cached tokens.
// Claude Code uses prompt caching, so most input goes through cache.
// The actual context size is input_tokens + cache_read + cache_creation.
func (u Usage) ContextTokens() int {
	return u.InputTokens + u.CacheReadTokens + u.CacheCreationTokens
}

// Message is the top-level unit displayed in the viewport.
type Message struct {
	UUID      string
	Timestamp time.Time
	Role      Role
	Blocks    []Block
	Usage     Usage // populated for assistant messages; zero for user messages
}

// SkillBlock holds a skill injection that was prepended as a user prompt block.
type SkillBlock struct {
	ID      string
	Name    string
	Content string
}

func (s SkillBlock) blockType() string { return "skill" }

// InterruptBlock represents a "[Request interrupted by user]" notice,
// attached to the message that preceded the interruption.
type InterruptBlock struct {
	ID   string
	Text string // e.g. "[Request interrupted by user]"
}

func (i InterruptBlock) blockType() string { return "interrupt" }

// CommandBlock represents a local Claude Code command (e.g. /clear) entered by the user.
// It replaces the raw XML-tagged text that Claude Code records in the session JSONL.
type CommandBlock struct {
	ID   string
	Name string // e.g. "/clear"
}

func (c CommandBlock) blockType() string { return "command" }

// SessionInfo describes a discovered JSONL session file.
type SessionInfo struct {
	Path         string
	ShortID      string // first 7 chars of the filename stem
	ProjectName  string // last path segment of the decoded project directory name
	ModTime      time.Time
	MessageCount int
	Active       bool // modified within last 5 minutes
}

// RootDir decodes the project root directory from the session file's parent
// directory name (Claude Code encodes the path by replacing "/" with "-").
func (s SessionInfo) RootDir() string {
	if s.Path == "" {
		return ""
	}
	encoded := filepath.Base(filepath.Dir(s.Path))
	return strings.ReplaceAll(encoded, "-", "/")
}
