//go:build darwin

package voxt

import (
	"os"
	"syscall"
	"time"
)

func fileInode(info os.FileInfo) uint64 {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(stat.Ino)
	}
	return 0
}

func (w *Watcher) watchLoop() {
	dirFD, err := syscall.Open(w.dir, syscall.O_EVTONLY, 0)
	if err != nil {
		w.dbExists.Store(false)
		return
	}
	defer syscall.Close(dirFD)
	kq, err := syscall.Kqueue()
	if err != nil {
		return
	}
	defer syscall.Close(kq)

	const wakeIdent = 1
	changes := []syscall.Kevent_t{
		{
			Ident:  uint64(dirFD),
			Filter: syscall.EVFILT_VNODE,
			Flags:  syscall.EV_ADD | syscall.EV_CLEAR,
			Fflags: syscall.NOTE_WRITE | syscall.NOTE_EXTEND | syscall.NOTE_ATTRIB | syscall.NOTE_RENAME | syscall.NOTE_LINK | syscall.NOTE_DELETE | syscall.NOTE_REVOKE,
		},
		{
			Ident:  wakeIdent,
			Filter: syscall.EVFILT_USER,
			Flags:  syscall.EV_ADD | syscall.EV_CLEAR,
		},
	}
	if _, err := syscall.Kevent(kq, changes, nil, nil); err != nil {
		return
	}
	w.setWake(kq, wakeIdent)
	defer w.clearWake()

	// SQLite in WAL mode updates .db, -wal, and -shm in place (and may recreate
	// or truncate -wal/-shm on checkpoints), so watch all three files alongside
	// directory vnode events.
	watchedFiles := make(map[int]string, 3)
	closeFiles := func() {
		for fd := range watchedFiles {
			_ = syscall.Close(fd)
		}
		clear(watchedFiles)
	}
	refreshFiles := func() {
		closeFiles()
		for _, path := range []string{w.path, w.path + "-wal", w.path + "-shm"} {
			fd, err := syscall.Open(path, syscall.O_EVTONLY, 0)
			if err != nil {
				continue
			}
			// Omit NOTE_ATTRIB on -shm to avoid spurious triggers from read-only
			// access time updates; write/extend/delete/rename cover all SQLite commits
			// and checkpoints.
			fflags := uint32(syscall.NOTE_WRITE | syscall.NOTE_EXTEND | syscall.NOTE_RENAME | syscall.NOTE_LINK | syscall.NOTE_DELETE | syscall.NOTE_REVOKE)
			if path != w.path+"-shm" {
				fflags |= syscall.NOTE_ATTRIB
			}
			fileChange := []syscall.Kevent_t{{
				Ident:  uint64(fd),
				Filter: syscall.EVFILT_VNODE,
				Flags:  syscall.EV_ADD | syscall.EV_CLEAR,
				Fflags: fflags,
			}}
			if _, err := syscall.Kevent(kq, fileChange, nil, nil); err != nil {
				_ = syscall.Close(fd)
				continue
			}
			watchedFiles[fd] = path
		}
	}
	defer closeFiles()
	refreshFiles()
	w.checkSignature(false)
	w.active.Store(true)
	defer w.active.Store(false)

	select {
	case <-w.stop:
		return
	default:
	}

	events := make([]syscall.Kevent_t, 16)
	pending := false
	pendingFileWrite := false
	var deadline time.Time
	flushPending := func() {
		force := pendingFileWrite
		pending = false
		pendingFileWrite = false
		w.checkSignature(force)
	}
	for {
		var timeout *syscall.Timespec
		if pending {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				flushPending()
				continue
			}
			ts := syscall.NsecToTimespec(remaining.Nanoseconds())
			timeout = &ts
		}
		n, err := syscall.Kevent(kq, nil, events, timeout)
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
				if pending {
					flushPending()
				}
				continue
			}
			return
		}
		if n == 0 {
			if pending {
				flushPending()
			}
			continue
		}
		wake := false
		dirGone := false
		dirChanged := false
		fileChanged := false
		fileWrite := false
		fileReplaced := false
		for _, event := range events[:n] {
			if event.Filter == syscall.EVFILT_USER && event.Ident == wakeIdent {
				wake = true
				continue
			}
			if event.Filter != syscall.EVFILT_VNODE {
				continue
			}
			if event.Ident == uint64(dirFD) {
				if event.Fflags&(syscall.NOTE_DELETE|syscall.NOTE_RENAME|syscall.NOTE_REVOKE) != 0 {
					dirGone = true
				}
				dirChanged = true
				continue
			}
			if watchedPath, ok := watchedFiles[int(event.Ident)]; ok {
				fileChanged = true
				isDataFile := watchedPath != w.path+"-shm"
				if isDataFile && event.Fflags&(syscall.NOTE_WRITE|syscall.NOTE_EXTEND|syscall.NOTE_DELETE|syscall.NOTE_RENAME|syscall.NOTE_REVOKE) != 0 {
					fileWrite = true
				}
				if event.Fflags&(syscall.NOTE_DELETE|syscall.NOTE_RENAME|syscall.NOTE_REVOKE) != 0 {
					fileReplaced = true
				}
			}
		}
		if wake {
			return
		}
		if dirGone {
			w.checkSignature(false)
			return
		}
		if dirChanged || fileReplaced {
			refreshFiles()
		}
		if dirChanged || fileChanged {
			pending = true
			if fileWrite {
				pendingFileWrite = true
			}
			deadline = time.Now().Add(w.debounce)
		}
	}
}

func (w *Watcher) setWake(kq int, ident uint64) {
	w.kqMu.Lock()
	w.kqFD = kq
	w.wakeIdent = ident
	w.kqMu.Unlock()
}

func (w *Watcher) clearWake() {
	w.kqMu.Lock()
	w.kqFD = -1
	w.wakeIdent = 0
	w.kqMu.Unlock()
}

func (w *Watcher) triggerStop() {
	w.kqMu.Lock()
	kq, ident := w.kqFD, w.wakeIdent
	w.kqMu.Unlock()
	if kq < 0 || ident == 0 {
		return
	}
	change := []syscall.Kevent_t{{
		Ident:  ident,
		Filter: syscall.EVFILT_USER,
		Flags:  syscall.EV_ADD | syscall.EV_CLEAR,
		Fflags: syscall.NOTE_TRIGGER,
	}}
	_, _ = syscall.Kevent(kq, change, nil, nil)
}
