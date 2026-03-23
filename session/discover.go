package session

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ActiveThreshold is how recently a session must have been modified to be
// considered active (shown with the "(active)" label in the picker).
const ActiveThreshold = 5 * time.Minute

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
	decoded := strings.ReplaceAll(filepath.Base(dir), "-", "/")
	projectName := filepath.Base(decoded)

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
		active := time.Since(info.ModTime()) < ActiveThreshold
		msgCount, err := countMessages(filepath.Join(dir, e.Name()))
		if err != nil {
			fmt.Fprintf(os.Stderr, "cctail: count messages %s: %v\n", e.Name(), err)
			continue
		}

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
func countMessages(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close() //nolint:errcheck
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	n := 0
	for scanner.Scan() {
		if len(scanner.Bytes()) > 0 {
			n++
		}
	}
	return n, scanner.Err()
}

// Discover finds sessions for the current working directory.
// Returns an empty slice (not an error) when no sessions exist.
func Discover(cwd string) ([]SessionInfo, error) {
	dir := ProjectDir(cwd)
	if _, err := os.Stat(dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return DiscoverInDir(dir)
}
