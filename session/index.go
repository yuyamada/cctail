package session

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// SubAgentIndex maps Agent tool_use ID to the sub-agent session file path.
type SubAgentIndex map[string]string

// SubAgentMeta holds metadata from a sub-agent's .meta.json file.
type SubAgentMeta struct {
	AgentType   string `json:"agentType"`
	Description string `json:"description"`
}

// rawProgressEntry extracts agent_progress fields from a JSONL progress line.
type rawProgressEntry struct {
	Type              string          `json:"type"`
	ParentToolUseID   string          `json:"parentToolUseID"`
	Data              json.RawMessage `json:"data"`
}

type rawAgentProgressData struct {
	Type    string `json:"type"`
	AgentID string `json:"agentId"`
}

// BuildSubAgentIndex scans a session's JSONL for agent_progress entries and
// links Agent tool_use IDs to sub-agent session files in the subagents/ directory.
//
// The linking mechanism:
//   - Parent session JSONL contains agent_progress entries with parentToolUseID
//     (= Agent tool_use id) and data.agentId
//   - Sub-agent sessions are stored at <sessionDir>/<sessionId>/subagents/agent-<agentId>.jsonl
//   - Meta data is at agent-<agentId>.meta.json
func BuildSubAgentIndex(sessionPath string) (SubAgentIndex, error) {
	sessionID := strings.TrimSuffix(filepath.Base(sessionPath), ".jsonl")
	sessionDir := filepath.Dir(sessionPath)
	subagentsDir := filepath.Join(sessionDir, sessionID, "subagents")

	// Check if subagents directory exists.
	if _, err := os.Stat(subagentsDir); err != nil {
		return make(SubAgentIndex), nil
	}

	// Scan the session JSONL for agent_progress entries to build
	// agentId -> Agent tool_use ID mapping.
	agentToToolUse, err := scanAgentProgress(sessionPath)
	if err != nil {
		return nil, err
	}

	// Match agentId to files in subagents/ directory.
	idx := make(SubAgentIndex)
	entries, err := os.ReadDir(subagentsDir)
	if err != nil {
		return idx, nil
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		// Extract agentId from filename: "agent-<agentId>.jsonl"
		agentID := strings.TrimSuffix(strings.TrimPrefix(name, "agent-"), ".jsonl")
		if agentID == "" || agentID == name {
			continue
		}
		toolUseID, ok := agentToToolUse[agentID]
		if !ok {
			continue
		}
		idx[toolUseID] = filepath.Join(subagentsDir, name)
	}
	return idx, nil
}

// scanAgentProgress reads a session JSONL and extracts agentId -> parentToolUseID
// mappings from agent_progress entries.
func scanAgentProgress(sessionPath string) (map[string]string, error) {
	f, err := os.Open(sessionPath)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck

	result := make(map[string]string)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var entry rawProgressEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			continue
		}
		if entry.Type != "progress" || entry.ParentToolUseID == "" {
			continue
		}
		var data rawAgentProgressData
		if err := json.Unmarshal(entry.Data, &data); err != nil {
			continue
		}
		if data.Type != "agent_progress" || data.AgentID == "" {
			continue
		}
		result[data.AgentID] = entry.ParentToolUseID
	}
	return result, scanner.Err()
}

// ReadSubAgentMeta reads the .meta.json file for a sub-agent session.
// Returns zero value if the file doesn't exist or can't be parsed.
func ReadSubAgentMeta(subagentPath string) SubAgentMeta {
	metaPath := strings.TrimSuffix(subagentPath, ".jsonl") + ".meta.json"
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return SubAgentMeta{}
	}
	var meta SubAgentMeta
	json.Unmarshal(data, &meta) //nolint:errcheck
	return meta
}
