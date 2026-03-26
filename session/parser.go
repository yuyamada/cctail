package session

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
)

var reCommandName = regexp.MustCompile(`<command-name>(.+?)</command-name>`)

// rawEntry is the top-level JSONL line structure.
type rawEntry struct {
	Type       string     `json:"type"`
	UUID       string     `json:"uuid"`
	ParentUUID string     `json:"parentUuid"`
	Timestamp  time.Time  `json:"timestamp"`
	Message    rawMessage `json:"message"`
}

type rawMessage struct {
	Content json.RawMessage `json:"content"`
	Usage   rawUsage        `json:"usage"`
}

type rawUsage struct {
	InputTokens         int `json:"input_tokens"`
	OutputTokens        int `json:"output_tokens"`
	CacheCreationTokens int `json:"cache_creation_input_tokens"`
	CacheReadTokens     int `json:"cache_read_input_tokens"`
}

type rawBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

// Parser incrementally parses JSONL lines and maintains ToolUse/ToolResult pairing state.
type Parser struct {
	pendingTools          map[string]*ToolCall // keyed by tool_use_id
	lastUpdatedTool       *ToolCall
	skillCount            int
	interruptCount        int
	commandCount          int
	pendingInterruptBlock *InterruptBlock
	lastEntryUUID         string // UUID of the last parsed entry
	lastEntryType         string // "user", "assistant", etc.
	isContinuation        bool   // true when the latest ParseLine is a continuation of the previous assistant
}

// NewParser creates a new Parser.
func NewParser() *Parser {
	return &Parser{pendingTools: make(map[string]*ToolCall)}
}

// ParseAll reads all lines from r and returns the complete message list and
// the Parser used, so callers can reuse it for incremental watching.
// tool_result entries are merged into existing ToolCall.Result fields.
// Messages that consist solely of tool_result blocks are not emitted as
// separate Message entries — they update existing ToolCalls in place.
func ParseAll(r io.Reader) ([]Message, *Parser, error) {
	p := NewParser()
	var messages []Message
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024) // 1 MB max line
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		msg, isToolResult, err := p.parseLine(line)
		if err != nil {
			fmt.Fprintf(os.Stderr, "cctail: line %d: %v\n", lineNum, err)
			continue
		}
		// Attach pending interrupt to the last emitted message.
		if ib := p.pendingInterruptBlock; ib != nil {
			p.pendingInterruptBlock = nil
			if len(messages) > 0 {
				messages[len(messages)-1].Blocks = append(messages[len(messages)-1].Blocks, *ib)
			}
		}
		if !isToolResult {
			// Merge consecutive assistant entries that form a single turn.
			if p.isContinuation && len(messages) > 0 {
				prev := &messages[len(messages)-1]
				prev.Blocks = append(prev.Blocks, msg.Blocks...)
				// Usage is last-entry-wins: output_tokens is cumulative within
				// a request, so the last entry has the correct total.
				prev.Usage = msg.Usage
			} else {
				messages = append(messages, msg)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, err
	}
	// Post-process: sync ToolCall.Result from pendingTools into emitted messages.
	// ToolCall values were copied into Message.Blocks at parse time; tool_results
	// arriving in later lines update the pendingTools pointer but not the copy.
	for mi := range messages {
		for bi, b := range messages[mi].Blocks {
			if tc, ok := b.(ToolCall); ok {
				if updated, found := p.pendingTools[tc.ID]; found {
					messages[mi].Blocks[bi] = *updated
				}
			}
		}
	}
	return messages, p, nil
}

// parseLine parses one JSONL line.
// isToolResult=true means the line was a user message containing only tool_result
// blocks — the caller should not add a new Message entry for it.
func (p *Parser) parseLine(line []byte) (msg Message, isToolResult bool, err error) {
	var entry rawEntry
	if err = json.Unmarshal(line, &entry); err != nil {
		return msg, false, err
	}

	msg.UUID = entry.UUID
	msg.Timestamp = entry.Timestamp

	// Detect continuation: an assistant entry whose parent is the previous
	// assistant entry belongs to the same turn and should be merged.
	p.isContinuation = entry.Type == "assistant" &&
		p.lastEntryType == "assistant" &&
		entry.ParentUUID == p.lastEntryUUID

	switch entry.Type {
	case "user":
		msg.Role = RoleUser
	case "assistant":
		msg.Role = RoleAssistant
	default:
		return msg, true, nil // unknown type (progress, system, etc.): skip silently
	}

	// Track for next continuation check.
	p.lastEntryUUID = entry.UUID
	p.lastEntryType = entry.Type

	if entry.Type == "assistant" {
		msg.Usage = Usage(entry.Message.Usage)
	}

	blocks, allToolResults, err := p.parseContent(entry.Message.Content)
	if err != nil {
		return msg, false, err
	}
	msg.Blocks = blocks
	// "[Request interrupted by user...]" is an internal Claude Code notice.
	// Detach it from the message stream and attach it to the preceding message
	// as an InterruptBlock (rendered with ⎿, toggleable).
	if msg.Role == RoleUser && len(blocks) == 1 {
		if tb, ok := blocks[0].(TextBlock); ok && strings.HasPrefix(tb.Text, "[Request interrupted by user") {
			id := fmt.Sprintf("interrupt-%d", p.interruptCount)
			p.interruptCount++
			p.pendingInterruptBlock = &InterruptBlock{ID: id, Text: tb.Text}
			return msg, true, nil // treat like tool_result: no new message
		}
	}
	// Caveat block: suppress entirely.
	if msg.Role == RoleUser && len(blocks) == 1 {
		if tb, ok := blocks[0].(TextBlock); ok {
			if strings.HasPrefix(tb.Text, "<local-command-caveat>") {
				return msg, true, nil
			}
			if m := reCommandName.FindStringSubmatch(tb.Text); m != nil {
				id := fmt.Sprintf("command-%d", p.commandCount)
				p.commandCount++
				msg.Blocks = []Block{CommandBlock{ID: id, Name: m[1]}}
				return msg, false, nil
			}
		}
	}
	return msg, allToolResults, nil
}

// parseContent decodes the content field (string or array) into Blocks.
// allToolResults is true when every block is a tool_result (so the Message
// itself should not be rendered as a standalone entry).
func (p *Parser) parseContent(raw json.RawMessage) ([]Block, bool, error) {
	if len(raw) == 0 {
		return nil, false, nil
	}

	// Content can be a plain string (user messages).
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, false, err
		}
		// Compaction summary injected by Claude Code when context is compressed.
		// It starts with this sentinel and is not real user input — skip it.
		if strings.HasPrefix(s, "This session is being continued from a previous conversation") {
			return nil, false, nil
		}
		if strings.HasPrefix(s, "Base directory for this skill:") {
			id := fmt.Sprintf("skill-%d", p.skillCount)
			p.skillCount++
			return []Block{SkillBlock{ID: id, Name: extractSkillName(s), Content: s}}, false, nil
		}
		return []Block{TextBlock{Text: s}}, false, nil
	}

	var rawBlocks []rawBlock
	if err := json.Unmarshal(raw, &rawBlocks); err != nil {
		return nil, false, err
	}

	var blocks []Block
	toolResultCount := 0
	for _, rb := range rawBlocks {
		switch rb.Type {
		case "text":
			if strings.HasPrefix(rb.Text, "Base directory for this skill:") {
				id := fmt.Sprintf("skill-%d", p.skillCount)
				p.skillCount++
				blocks = append(blocks, SkillBlock{ID: id, Name: extractSkillName(rb.Text), Content: rb.Text})
			} else {
				blocks = append(blocks, TextBlock{Text: rb.Text})
			}
		case "tool_use":
			tc := &ToolCall{ID: rb.ID, Name: rb.Name, Input: rb.Input}
			p.pendingTools[rb.ID] = tc
			blocks = append(blocks, *tc)
		case "tool_result":
			toolResultCount++
			// Decode result content (can be string or array with text blocks).
			var content string
			if len(rb.Content) > 0 && rb.Content[0] == '"' {
				_ = json.Unmarshal(rb.Content, &content)
			} else {
				// Array of content blocks — join text fields.
				var arr []rawBlock
				if err := json.Unmarshal(rb.Content, &arr); err == nil {
					for _, b := range arr {
						content += b.Text
					}
				}
			}
			if tc, ok := p.pendingTools[rb.ToolUseID]; ok {
				tc.Result = &ToolResult{Content: content, IsError: rb.IsError}
				p.lastUpdatedTool = tc
			}
		}
	}

	allToolResults := toolResultCount > 0 && toolResultCount == len(rawBlocks)
	return blocks, allToolResults, nil
}

// ParseLine parses a single JSONL line and returns the parsed message.
// Returns isToolResult=true if the line should not produce a new Message entry.
func (p *Parser) ParseLine(line []byte) (Message, bool, error) {
	p.lastUpdatedTool = nil
	p.pendingInterruptBlock = nil
	return p.parseLine(line)
}

// IsContinuation reports whether the last ParseLine call produced a message
// that is a continuation of the previous assistant turn (same turn, separate
// JSONL entry). The caller should merge it into the existing message.
func (p *Parser) IsContinuation() bool {
	return p.isContinuation
}

// LastUpdatedTool returns the most recently updated ToolCall after a ParseLine
// call that processed a tool_result, or nil if no tool_result was processed.
func (p *Parser) LastUpdatedTool() *ToolCall {
	return p.lastUpdatedTool
}

// PendingInterruptBlock returns the InterruptBlock detected by the most recent
// ParseLine call, or nil if none was found. The block should be appended to the
// last rendered message by the caller.
func (p *Parser) PendingInterruptBlock() *InterruptBlock {
	return p.pendingInterruptBlock
}

// extractSkillName derives a "namespace:skill" name from the first line of a
// skill injection block ("Base directory for this skill: /path/skills/ns/name").
func extractSkillName(text string) string {
	firstLine := text
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		firstLine = text[:i]
	}
	_, path, _ := strings.Cut(firstLine, ": ")
	path = strings.TrimSpace(path)
	if i := strings.LastIndex(path, "/skills/"); i >= 0 {
		path = path[i+len("/skills/"):]
	}
	return strings.ReplaceAll(path, "/", ":")
}

// ParseAllFromPath opens a JSONL file and parses all messages.
// This is a convenience wrapper around ParseAll for loading sub-agent sessions.
func ParseAllFromPath(path string) ([]Message, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck
	msgs, _, err := ParseAll(f)
	return msgs, err
}
