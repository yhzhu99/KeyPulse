package rime

import (
	_ "embed"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/yhzhu99/KeyPulse/internal/collector"
	"github.com/yhzhu99/KeyPulse/internal/store"
)

//go:embed keypulse_stats.lua
var luaScript []byte

type Status int

const (
	StatusUnknown Status = iota
	StatusInstalled
	StatusConnected
)

type Watcher struct {
	mu                  sync.RWMutex
	home, events, state string
	offset              int64
	lastSig             fileSig
	pending             string
	chinese             bool
	installed           bool
	status              Status
	started             bool
	stop                chan struct{}
	done                chan struct{}
	onCommit            func(time.Time, string, int, int, int)
}

type fileSig struct {
	inode uint64
	size  int64
	mod   time.Time
}

func NewWatcher(home string, onCommit func(time.Time, string, int, int, int)) *Watcher {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	dir := filepath.Join(home, "Library", "Application Support", "KeyPulse")
	return &Watcher{
		home: home, events: filepath.Join(dir, "rime-events.ndjson"), state: filepath.Join(dir, "rime-state.json"),
		stop: make(chan struct{}), done: make(chan struct{}), onCommit: onCommit, status: StatusUnknown,
	}
}

// EnsureInstalled installs the bundled processor for the current user's Rime.
func EnsureInstalled() error { return NewWatcher("", nil).EnsureInstalled() }

func (w *Watcher) EnsureInstalled() error {
	rimeDir := filepath.Join(w.home, "Library", "Rime")
	if _, err := os.Stat(rimeDir); err != nil {
		return err
	}
	luaPath := filepath.Join(rimeDir, "lua", "keypulse_stats.lua")
	if err := os.MkdirAll(filepath.Dir(luaPath), 0755); err != nil {
		return err
	}
	changed := writeIfChanged(luaPath, luaScript)

	yamlPath := filepath.Join(rimeDir, "flypy.custom.yaml")
	old, err := os.ReadFile(yamlPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	merged, yamlChanged := mergeProcessorPatch(string(old))
	if yamlChanged {
		if err := os.WriteFile(yamlPath, []byte(merged), 0600); err != nil {
			return err
		}
		changed = true
	}

	w.mu.Lock()
	w.installed = true
	w.status = StatusInstalled
	w.mu.Unlock()
	if changed {
		_ = exec.Command("/Library/Input Methods/Squirrel.app/Contents/MacOS/Squirrel", "--reload").Run()
	}
	return nil
}

const processorKey = `"engine/processors/@after 0": "lua_processor@*keypulse_stats"`

func mergeProcessorPatch(text string) (string, bool) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "engine/processors/@after 0:") && !strings.Contains(trimmed, `"engine/processors/@after 0"`) && strings.Contains(trimmed, "lua_processor@*keypulse_stats") {
			indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
			lines[i] = indent + processorKey
			return strings.Join(lines, "\n"), true
		}
	}
	if hasProcessorPatch(text) {
		return text, false
	}
	for i, line := range lines {
		if strings.TrimSpace(line) != "patch:" {
			continue
		}
		lines = append(lines, "")
		copy(lines[i+2:], lines[i+1:])
		lines[i+1] = "  " + processorKey
		return strings.Join(lines, "\n"), true
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text + "patch:\n  " + processorKey + "\n", true
}

func hasProcessorPatch(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		compact := strings.ReplaceAll(strings.TrimSpace(line), " ", "")
		if strings.Contains(compact, `"engine/processors/@after0":"lua_processor@*keypulse_stats"`) ||
			strings.Contains(compact, "engine/processors/@after0:lua_processor@*keypulse_stats") {
			return true
		}
	}
	return false
}

func writeIfChanged(path string, data []byte) bool {
	old, err := os.ReadFile(path)
	if err == nil && string(old) == string(data) {
		return false
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return false
	}
	return os.WriteFile(path, data, 0600) == nil
}

func (w *Watcher) Start() {
	w.mu.Lock()
	if w.started {
		w.mu.Unlock()
		return
	}
	w.started = true
	w.mu.Unlock()
	go w.loop()
}

func (w *Watcher) Stop() {
	w.mu.Lock()
	started := w.started
	w.mu.Unlock()
	if !started {
		return
	}
	select {
	case <-w.stop:
	default:
		close(w.stop)
	}
	<-w.done
}

func (w *Watcher) IsChineseMode() bool { w.mu.RLock(); defer w.mu.RUnlock(); return w.chinese }
func (w *Watcher) Status() Status      { w.mu.RLock(); defer w.mu.RUnlock(); return w.status }

func (w *Watcher) loop() {
	defer close(w.done)
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			w.consume()
		case <-w.stop:
			return
		}
	}
}

func inodeOf(info os.FileInfo) uint64 {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}
	return uint64(stat.Ino)
}

func (w *Watcher) consume() {
	w.readState()
	info, err := os.Stat(w.events)
	if err != nil {
		return
	}
	sig := fileSig{inode: inodeOf(info), size: info.Size(), mod: info.ModTime()}
	if sig.inode != 0 && w.lastSig.inode != 0 && sig.inode != w.lastSig.inode {
		w.offset = 0
		w.pending = ""
	}
	if info.Size() < w.offset {
		w.offset = 0
		w.pending = ""
	}
	if sig == w.lastSig && info.Size() == w.offset {
		return
	}
	f, err := os.Open(w.events)
	if err != nil {
		return
	}
	defer f.Close()
	if _, err := f.Seek(w.offset, 0); err != nil {
		return
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return
	}
	w.offset += int64(len(data))
	w.pending += string(data)
	parts := strings.Split(w.pending, "\n")
	w.pending = parts[len(parts)-1]
	for _, line := range parts[:len(parts)-1] {
		if line == "" {
			continue
		}
		var event struct {
			TS      int64 `json:"ts"`
			Zh      int   `json:"zh"`
			EnWords int   `json:"en_words"`
			EnChars int   `json:"en_chars"`
		}
		if json.Unmarshal([]byte(line), &event) != nil {
			continue
		}
		if w.onCommit != nil {
			w.onCommit(time.Unix(event.TS, 0), collector.FrontmostApp(), event.Zh, event.EnWords, event.EnChars)
		}
	}
	w.lastSig = sig
	if info.Size() > 64*1024 && w.offset >= info.Size() && w.pending == "" {
		if os.Truncate(w.events, 0) == nil {
			w.offset = 0
			w.lastSig = fileSig{}
		}
	}
}

func (w *Watcher) readState() {
	data, err := os.ReadFile(w.state)
	if err != nil {
		return
	}
	var state struct {
		ASCII bool `json:"ascii_mode"`
	}
	if json.Unmarshal(data, &state) == nil {
		w.mu.Lock()
		w.chinese = !state.ASCII
		w.status = StatusConnected
		w.mu.Unlock()
	}
}

func AddRimeToStore(s *store.Store, at time.Time, app string, zh, enWords, enChars int) error {
	return s.AddRimeCommit(at, app, zh, enWords, enChars)
}
