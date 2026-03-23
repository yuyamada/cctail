package ui

import "github.com/yuyamada/cctail/session"

// FilterMode controls which message types are visible in the viewport.
type FilterMode int

const (
	FilterAll       FilterMode = iota // show everything (default)
	FilterUser                        // user messages only
	FilterAssistant                   // assistant text only
	FilterTools                       // tool calls only
	FilterErrors                      // error tool results only
)

// FilterLabel returns a short label for display in the footer.
func (f FilterMode) FilterLabel() string {
	switch f {
	case FilterUser:
		return "user"
	case FilterAssistant:
		return "assistant"
	case FilterTools:
		return "tools"
	case FilterErrors:
		return "errors"
	default:
		return ""
	}
}

// shouldRenderBlock returns true if the block should be rendered under the
// current filter mode. When filterMode is FilterAll, everything passes.
func shouldRenderBlock(mode FilterMode, msg session.Message, block session.Block) bool {
	if mode == FilterAll {
		return true
	}
	switch b := block.(type) {
	case session.TextBlock:
		if mode == FilterUser && msg.Role == session.RoleUser {
			return true
		}
		if mode == FilterAssistant && msg.Role == session.RoleAssistant {
			return true
		}
		return false
	case session.ToolCall:
		if mode == FilterErrors {
			return b.Result != nil && b.Result.IsError
		}
		return mode == FilterTools
	case session.SkillBlock:
		return mode == FilterTools
	case session.CommandBlock:
		return mode == FilterUser
	case session.InterruptBlock:
		return true // always show interrupts
	}
	return mode == FilterAll
}
