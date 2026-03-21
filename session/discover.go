package session

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// EncodeProjectPath converts an absolute filesystem path to the directory name
// Claude Code uses under ~/.claude/projects/.
// Algorithm: replace every "/" with "-". The leading "-" from the root "/"
// is kept as-is (Claude Code uses this convention).
func EncodeProjectPath(absPath string) string {
	return strings.ReplaceAll(absPath, "/", "-")
}

// ProjectDir returns the ~/.claude/projects/<encoded> directory for the given
// absolute working directory path.
func ProjectDir(cwd string) string {
	home, _ := os.UserHomeDir()
	encoded := EncodeProjectPath(cwd)
	return filepath.Join(home, ".claude", "projects", encoded)
}

// DiscoverInDir lists all *.jsonl files in dir, sorted newest-first.
// ProjectName is derived from the last hyphen-separated segment of dir's base name.
func DiscoverInDir(dir string) ([]SessionInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read dir %s: %w", dir, err)
	}

	// Derive project name from the encoded directory name.
	encoded := filepath.Base(dir)
	parts := strings.Split(encoded, "-")
	projectName := parts[len(parts)-1]

	var sessions []SessionInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		stem := strings.TrimSuffix(e.Name(), ".jsonl")
		shortID := stem
		if len(stem) > 7 {
			shortID = stem[:7]
		}
		active := time.Since(info.ModTime()) < 5*time.Minute
		msgCount := countMessages(filepath.Join(dir, e.Name()))

		sessions = append(sessions, SessionInfo{
			Path:         filepath.Join(dir, e.Name()),
			ShortID:      shortID,
			ProjectName:  projectName,
			ModTime:      info.ModTime(),
			MessageCount: msgCount,
			Active:       active,
		})
	}

	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].ModTime.After(sessions[j].ModTime)
	})
	return sessions, nil
}

// countMessages returns the number of non-empty lines in the file.
func countMessages(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	n := 0
	for scanner.Scan() {
		if len(scanner.Bytes()) > 0 {
			n++
		}
	}
	return n
}

// Discover finds sessions for the current working directory.
// Returns an empty slice (not an error) when no sessions exist.
func Discover(cwd string) ([]SessionInfo, error) {
	dir := ProjectDir(cwd)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, nil
	}
	return DiscoverInDir(dir)
}
