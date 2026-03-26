package session

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// SubAgentIndex maps parentToolUseID to the sub-agent session file path.
type SubAgentIndex map[string]string

// rawFirstLine is a lightweight struct to extract parentToolUseID from
// the first line of a JSONL session file.
type rawFirstLine struct {
	ParentToolUseID string `json:"parentToolUseID"`
}

// BuildSubAgentIndex scans the first line of every .jsonl file in dir and
// builds an index mapping parentToolUseID to the session file path.
// Files without parentToolUseID (parent sessions) are skipped.
func BuildSubAgentIndex(dir string) (SubAgentIndex, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	idx := make(SubAgentIndex)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		ptid, err := readParentToolUseID(path)
		if err != nil || ptid == "" {
			continue
		}
		idx[ptid] = path
	}
	return idx, nil
}

// readParentToolUseID reads only the first line of the file and extracts
// the parentToolUseID field. Returns "" if the field is absent.
func readParentToolUseID(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close() //nolint:errcheck

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	if !scanner.Scan() {
		return "", scanner.Err()
	}

	var fl rawFirstLine
	if err := json.Unmarshal(scanner.Bytes(), &fl); err != nil {
		return "", err
	}
	return fl.ParentToolUseID, nil
}
