package voxt

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Status describes the live visibility of the Voxt database and kqueue watcher.
type Status int

const (
	StatusMissing Status = iota
	StatusReady
	StatusWatching
)

const defaultDebounce = 250 * time.Millisecond

// FileSignature is the inexpensive change signal for the live SQLite database,
// WAL, and SHM files, including inode tracking for checkpoint/replace detection.
// SHM mtime is intentionally excluded because SQLite WAL-index recovery may
// refresh -shm timestamps during read-only opens when no writer is attached.
type FileSignature struct {
	DBExists    bool
	DBInode     uint64
	DBSize      int64
	DBModified  time.Time
	WALExists   bool
	WALInode    uint64
	WALSize     int64
	WALModified time.Time
	SHMExists   bool
	SHMInode    uint64
}

func statTriple(path string) (exists bool, inode uint64, size int64, mod time.Time) {
	info, err := os.Stat(path)
	if err != nil {
		return false, 0, 0, time.Time{}
	}
	return true, fileInode(info), info.Size(), info.ModTime()
}

func Signature(path string) FileSignature {
	dbExists, dbInode, dbSize, dbMod := statTriple(path)
	walExists, walInode, walSize, walMod := statTriple(path + "-wal")
	shmExists, shmInode, _, _ := statTriple(path + "-shm")
	return FileSignature{
		DBExists:    dbExists,
		DBInode:     dbInode,
		DBSize:      dbSize,
		DBModified:  dbMod,
		WALExists:   walExists,
		WALInode:    walInode,
		WALSize:     walSize,
		WALModified: walMod,
		SHMExists:   shmExists,
		SHMInode:    shmInode,
	}
}

func (signature FileSignature) Equal(other FileSignature) bool {
	return signature == other
}

func (syncer *Syncer) Signature() FileSignature {
	return Signature(filepath.Clean(syncer.Path))
}

// Watcher observes the VoxtNew directory and SQLite db/wal/shm files with
// kqueue, reporting changes after a low-latency debounce window.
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
	dbExists  atomic.Bool
	kqMu      sync.Mutex
	kqFD      int
	wakeIdent uint64
}

func NewWatcher(path string, onChange func(FileSignature)) *Watcher {
	if path == "" {
		path = DefaultPath()
	}
	path = filepath.Clean(path)
	w := &Watcher{
		path: path, dir: filepath.Dir(path), debounce: defaultDebounce,
		onChange: onChange, stop: make(chan struct{}), done: make(chan struct{}),
		kqFD: -1,
	}
	sig := Signature(path)
	w.lastSig = sig
	w.dbExists.Store(sig.DBExists)
	return w
}

func (w *Watcher) Start() {
	w.mu.Lock()
	if w.started {
		w.mu.Unlock()
		return
	}
	w.started = true
	sig := Signature(w.path)
	w.lastSig = sig
	w.dbExists.Store(sig.DBExists)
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

// Status reports the real-time state of the Voxt database and watcher without
// issuing syscalls on UI frames.
func (w *Watcher) Status() Status {
	if w == nil || !w.dbExists.Load() {
		return StatusMissing
	}
	if w.active.Load() {
		return StatusWatching
	}
	return StatusReady
}

func (w *Watcher) run() {
	defer close(w.done)
	w.watchLoop()
}

func (w *Watcher) checkSignature(forceFileWrite bool) {
	signature := Signature(w.path)
	w.dbExists.Store(signature.DBExists)
	w.mu.Lock()
	unchanged := signature.Equal(w.lastSig)
	if unchanged && !(forceFileWrite && signature.DBExists) {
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
