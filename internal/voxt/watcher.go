package voxt

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// FileSignature is the inexpensive change signal for the live database and WAL.
type FileSignature struct {
	DBExists    bool
	DBSize      int64
	DBModified  time.Time
	WALExists   bool
	WALSize     int64
	WALModified time.Time
}

func Signature(path string) FileSignature {
	return FileSignature{
		DBExists:    exists(path),
		DBSize:      size(path),
		DBModified:  modified(path),
		WALExists:   exists(path + "-wal"),
		WALSize:     size(path + "-wal"),
		WALModified: modified(path + "-wal"),
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func size(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func modified(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

func (signature FileSignature) Equal(other FileSignature) bool {
	return signature == other
}

func (syncer *Syncer) Signature() FileSignature {
	return Signature(filepath.Clean(syncer.Path))
}

// Watcher observes the VoxtNew directory with kqueue and reports only real
// database or WAL signature changes after a 500ms debounce window.
type Watcher struct {
	mu        sync.Mutex
	path, dir string
	debounce  time.Duration
	onChange  func(FileSignature)
	lastSig   FileSignature
	started   bool
	stop      chan struct{}
	done      chan struct{}
	stopOnce  sync.Once
	active    atomic.Bool
	kqMu      sync.Mutex
	kqFD      int
	wakeIdent uint64
}

func NewWatcher(path string, onChange func(FileSignature)) *Watcher {
	if path == "" {
		path = DefaultPath()
	}
	path = filepath.Clean(path)
	return &Watcher{
		path: path, dir: filepath.Dir(path), debounce: 500 * time.Millisecond,
		onChange: onChange, stop: make(chan struct{}), done: make(chan struct{}),
		kqFD: -1,
	}
}

func (w *Watcher) Start() {
	w.mu.Lock()
	if w.started {
		w.mu.Unlock()
		return
	}
	w.started = true
	w.lastSig = Signature(w.path)
	w.mu.Unlock()
	go w.run()
}

func (w *Watcher) Stop() {
	w.mu.Lock()
	started := w.started
	w.mu.Unlock()
	if !started {
		return
	}
	w.stopOnce.Do(func() { close(w.stop) })
	w.triggerStop()
	<-w.done
}

func (w *Watcher) Active() bool { return w.active.Load() }

func (w *Watcher) run() {
	defer close(w.done)
	w.watchLoop()
}

func (w *Watcher) checkSignature() {
	signature := Signature(w.path)
	w.mu.Lock()
	if signature.Equal(w.lastSig) {
		w.mu.Unlock()
		return
	}
	w.lastSig = signature
	callback := w.onChange
	w.mu.Unlock()
	if callback != nil {
		callback(signature)
	}
}
