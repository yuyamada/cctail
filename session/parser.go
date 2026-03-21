package session

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// rawEntry is the top-level JSONL line structure.
type rawEntry struct {
	Type      string     `json:"type"`
	UUID      string     `json:"uuid"`
	Timestamp time.Time  `json:"timestamp"`
	Message   rawMessage `json:"message"`
}

type rawMessage struct {
	Content json.RawMessage `json:"content"`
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
	pendingTools map[string]*ToolCall // keyed by tool_use_id
}

// NewParser creates a new Parser.
func NewParser() *Parser {
	return &Parser{pendingTools: make(map[string]*ToolCall)}
}

// ParseAll reads all lines from r and returns the complete message list.
// tool_result entries are merged into existing ToolCall.Result fields.
// Messages that consist solely of tool_result blocks are not emitted as
// separate Message entries — they update existing ToolCalls in place.
func ParseAll(r io.Reader) ([]Message, error) {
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
			fmt.Fprintf(io.Discard, "cctail: line %d: %v\n", lineNum, err)
			continue
		}
		if !isToolResult {
			messages = append(messages, msg)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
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
	return messages, nil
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

	switch entry.Type {
	case "user":
		msg.Role = RoleUser
	case "assistant":
		msg.Role = RoleAssistant
	default:
		return msg, false, fmt.Errorf("unknown type %q", entry.Type)
	}

	blocks, allToolResults, err := p.parseContent(entry.Message.Content)
	if err != nil {
		return msg, false, err
	}
	msg.Blocks = blocks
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
			blocks = append(blocks, TextBlock{Text: rb.Text})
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
			}
		}
	}

	allToolResults := toolResultCount > 0 && toolResultCount == len(rawBlocks)
	return blocks, allToolResults, nil
}

// ExportParseLine is the exported version of parseLine for use in main.
// Returns isToolResult=true if the line should not produce a new Message entry.
func (p *Parser) ExportParseLine(line []byte) (Message, bool, error) {
	return p.parseLine(line)
}
