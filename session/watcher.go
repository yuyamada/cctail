package session

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Watcher tails a JSONL file and emits new lines on the Lines() channel.
// Status events (e.g., "file removed", "polling") are sent on the Status() channel.
type Watcher struct {
	path              string
	lines             chan []byte
	status            chan string
	done              chan struct{}
	closeOnce         sync.Once
	closeChannelsOnce sync.Once
	polling           atomic.Bool
}

// NewWatcher opens path, seeks to the end, and starts watching for new lines.
// Set CCTAIL_FORCE_POLL=1 to skip fsnotify and use polling (useful for testing).
func NewWatcher(path string) (*Watcher, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	offset, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	_ = f.Close()

	w := &Watcher{
		path:   path,
		lines:  make(chan []byte, 64),
		status: make(chan string, 8),
		done:   make(chan struct{}),
	}

	if os.Getenv("CCTAIL_FORCE_POLL") == "1" {
		w.polling.Store(true)
		go w.pollLoop(offset)
		return w, nil
	}

	fsw, err := fsnotify.NewWatcher()
	if err != nil || fsw.Add(path) != nil {
		w.polling.Store(true)
		go w.pollLoop(offset)
		return w, nil
	}

	go w.fsnotifyLoop(fsw, offset)
	return w, nil
}

// Lines returns the channel on which new raw JSONL lines are delivered.
func (w *Watcher) Lines() <-chan []byte { return w.lines }

// Status returns the channel on which status label strings are delivered.
func (w *Watcher) Status() <-chan string { return w.status }

// Close stops the watcher.
func (w *Watcher) Close() {
	w.closeOnce.Do(func() { close(w.done) })
}

// IsPolling reports whether the watcher is in polling mode.
func (w *Watcher) IsPolling() bool { return w.polling.Load() }

func (w *Watcher) closeOutputChannels() {
	w.closeChannelsOnce.Do(func() {
		close(w.lines)
		close(w.status)
	})
}

func (w *Watcher) fsnotifyLoop(fsw *fsnotify.Watcher, startOffset int64) {
	defer fsw.Close() //nolint:errcheck
	spawned := false
	defer func() {
		if !spawned {
			w.closeOutputChannels()
		}
	}()
	offset := startOffset
	for {
		select {
		case <-w.done:
			return
		case event, ok := <-fsw.Events:
			if !ok {
				return
			}
			if event.Has(fsnotify.Write) {
				offset = w.readNewLines(offset)
			}
			if event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
				select {
				case w.status <- "file removed":
				default:
				}
				return
			}
		case <-fsw.Errors:
			w.polling.Store(true)
			spawned = true
			go w.pollLoop(offset)
			return
		}
	}
}

func (w *Watcher) pollLoop(startOffset int64) {
	defer w.closeOutputChannels()
	offset := startOffset
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-w.done:
			return
		case <-ticker.C:
			if _, err := os.Stat(w.path); os.IsNotExist(err) {
				select {
				case w.status <- "file removed":
				default:
				}
				return
			}
			offset = w.readNewLines(offset)
		}
	}
}

func (w *Watcher) readNewLines(startOffset int64) int64 {
	f, err := os.Open(w.path)
	if err != nil {
		return startOffset
	}
	defer f.Close() //nolint:errcheck

	if _, err := f.Seek(startOffset, io.SeekStart); err != nil {
		return startOffset
	}

	data, err := io.ReadAll(f)
	if err != nil {
		return startOffset
	}

	offset := startOffset
	for {
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			break // incomplete line — wait for next write event
		}
		line := data[:idx]
		data = data[idx+1:]
		offset += int64(idx) + 1
		if len(line) == 0 {
			continue
		}
		cp := make([]byte, len(line))
		copy(cp, line)
		select {
		case w.lines <- cp:
		case <-w.done:
			return offset
		}
	}
	return offset
}
