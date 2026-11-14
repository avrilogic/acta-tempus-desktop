// Package eventlog keeps the recorder's event log: the newest entries in
// memory for the log view, and every entry appended to session-recorder.log.
package eventlog

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const maxEntries = 1000

// FileName is the log file inside the output directory. It keeps the name from
// before the rename to ScreenDVR so existing logs continue.
const FileName = "session-recorder.log"

// Entry is one line of the event log.
type Entry struct {
	Time time.Time
	Msg  string
}

var (
	mu      sync.Mutex
	entries []Entry
	file    *os.File
)

// Init opens (or creates) the log file in outputDir. Without it, entries are
// kept in memory only.
func Init(outputDir string) {
	path := filepath.Join(outputDir, FileName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	mu.Lock()
	file = f
	mu.Unlock()
}

// Add records an event.
func Add(format string, args ...any) {
	mu.Lock()
	defer mu.Unlock()
	entry := Entry{Time: time.Now(), Msg: fmt.Sprintf(format, args...)}
	entries = append(entries, entry)
	if len(entries) > maxEntries {
		entries = entries[len(entries)-maxEntries:]
	}
	if file != nil {
		fmt.Fprintf(file, "[%s] %s\n", entry.Time.Format("2006-01-02 15:04:05.000"), entry.Msg)
	}
}

// Entries returns a copy of the in-memory entries, oldest first.
func Entries() []Entry {
	mu.Lock()
	defer mu.Unlock()
	out := make([]Entry, len(entries))
	copy(out, entries)
	return out
}

// Clear empties the in-memory entries. The log file is left alone.
func Clear() {
	mu.Lock()
	entries = entries[:0]
	mu.Unlock()
}
