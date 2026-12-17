package rime

import (
	_ "embed"
	"encoding/json"
	"fmt"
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

type stateFileSig struct {
	inode   uint64
	size    int64
	modNano int64
}

func stateSignature(info os.FileInfo) stateFileSig {
	var inode uint64
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		inode = uint64(stat.Ino)
	}
	return stateFileSig{inode: inode, size: info.Size(), modNano: info.ModTime().UnixNano()}
}

const (
	liveCommitMaxAge = 15 * time.Second
	liveCommitMaxFtr = 5 * time.Second
)

type Watcher struct {
	mu            sync.RWMutex
	home, dir     string
	events, state string
	stateSig      stateFileSig
	hasStateSig   bool
	chinese       bool
	installed     bool
	status        Status
	started       bool
	stop          chan struct{}
	done          chan struct{}
	stopOnce      sync.Once
	consumeMu     sync.Mutex
	kqMu          sync.Mutex
	kqFD          int
	wakeIdent     uint64
	onCommit      func(time.Time, string, int, int, int)
	frontmost     func() string
	now           func() time.Time
}

func NewWatcher(home string, onCommit func(time.Time, string, int, int, int)) *Watcher {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	dir := filepath.Join(home, "Library", "Application Support", "KeyPulse")
	return &Watcher{
		home: home, dir: dir,
		events: filepath.Join(dir, "rime-events.ndjson"),
		state:  filepath.Join(dir, "rime-state.json"),
		stop:   make(chan struct{}), done: make(chan struct{}),
		onCommit: onCommit, status: StatusUnknown, kqFD: -1,
		frontmost: collector.FrontmostApp,
		now:       time.Now,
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
	go w.run()
}

func (w *Watcher) Stop() {
	w.mu.RLock()
	started := w.started
	w.mu.RUnlock()
	if !started {
		return
	}
	w.stopOnce.Do(func() { close(w.stop) })
	w.triggerStop()
	<-w.done
}

func (w *Watcher) IsChineseMode() bool { w.mu.RLock(); defer w.mu.RUnlock(); return w.chinese }
func (w *Watcher) Status() Status      { w.mu.RLock(); defer w.mu.RUnlock(); return w.status }

func (w *Watcher) run() {
	defer close(w.done)
	if err := os.MkdirAll(w.dir, 0755); err != nil {
		<-w.stop
		return
	}
	w.sweepProcessing()
	w.watchLoop()
}

func (w *Watcher) sweepProcessing() {
	matches, err := filepath.Glob(filepath.Join(w.dir, "rime-events.processing.*"))
	if err != nil {
		return
	}
	for _, path := range matches {
		_ = os.Remove(path)
	}
}

func (w *Watcher) consume() {
	w.consumeMu.Lock()
	defer w.consumeMu.Unlock()
	w.readState()
	w.consumeEvents()
}

func (w *Watcher) consumeEvents() {
	processing := filepath.Join(w.dir, fmt.Sprintf("rime-events.processing.%d", os.Getpid()))
	if err := os.Rename(w.events, processing); err != nil {
		return
	}
	defer os.Remove(processing)
	data, err := os.ReadFile(processing)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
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
			at := time.Unix(event.TS, 0)
			w.onCommit(at, w.resolveCommitApp(at), event.Zh, event.EnWords, event.EnChars)
		}
	}
}

func (w *Watcher) resolveCommitApp(at time.Time) string {
	nowFn := w.now
	if nowFn == nil {
		nowFn = time.Now
	}
	age := nowFn().Sub(at)
	if age > liveCommitMaxAge || age < -liveCommitMaxFtr {
		// Commits queued while KeyPulse was closed have no reliable live frontmost app.
		return store.AppSourceRime
	}
	frontFn := w.frontmost
	if frontFn == nil {
		frontFn = collector.FrontmostApp
	}
	app := strings.TrimSpace(frontFn())
	if app == "" || app == "未知应用" || app == "未命名应用" {
		return store.AppSourceRime
	}
	return app
}

func (w *Watcher) readState() {
	info, err := os.Stat(w.state)
	if err != nil {
		return
	}
	sig := stateSignature(info)
	w.mu.RLock()
	unchanged := w.hasStateSig && w.stateSig == sig
	w.mu.RUnlock()
	if unchanged {
		return
	}
	data, err := os.ReadFile(w.state)
	if err != nil {
		return
	}
	var state struct {
		ASCII bool `json:"ascii_mode"`
	}
	if json.Unmarshal(data, &state) != nil {
		return
	}
	w.mu.Lock()
	w.stateSig = sig
	w.hasStateSig = true
	w.chinese = !state.ASCII
	w.status = StatusConnected
	w.mu.Unlock()
}

func AddRimeToStore(s *store.Store, at time.Time, app string, zh, enWords, enChars int) error {
	return s.AddRimeCommit(at, app, zh, enWords, enChars)
}
