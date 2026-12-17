//go:build darwin

package voxt

import (
	"syscall"
	"time"
)

func (w *Watcher) watchLoop() {
	dirFD, err := syscall.Open(w.dir, syscall.O_EVTONLY, 0)
	if err != nil {
		// VoxtNew may not exist yet; main keeps a 10-minute fallback so it can
		// retry without a high-frequency polling loop.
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
			Fflags: syscall.NOTE_WRITE | syscall.NOTE_EXTEND | syscall.NOTE_ATTRIB | syscall.NOTE_RENAME | syscall.NOTE_LINK,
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

	// SQLite updates existing db/WAL files in place, which a directory vnode
	// does not report, so watch both existing files as well as directory
	// create/rename events.
	watchedFiles := make(map[int]struct{})
	closeFiles := func() {
		for fd := range watchedFiles {
			_ = syscall.Close(fd)
		}
		watchedFiles = make(map[int]struct{})
	}
	refreshFiles := func() {
		closeFiles()
		for _, path := range []string{w.path, w.path + "-wal"} {
			fd, err := syscall.Open(path, syscall.O_EVTONLY, 0)
			if err != nil {
				continue
			}
			fileChange := []syscall.Kevent_t{{
				Ident:  uint64(fd),
				Filter: syscall.EVFILT_VNODE,
				Flags:  syscall.EV_ADD | syscall.EV_CLEAR,
				Fflags: syscall.NOTE_WRITE | syscall.NOTE_EXTEND | syscall.NOTE_ATTRIB | syscall.NOTE_RENAME | syscall.NOTE_LINK | syscall.NOTE_DELETE,
			}}
			if _, err := syscall.Kevent(kq, fileChange, nil, nil); err != nil {
				_ = syscall.Close(fd)
				continue
			}
			watchedFiles[fd] = struct{}{}
		}
	}
	defer closeFiles()
	refreshFiles()
	w.checkSignature()
	w.active.Store(true)
	defer w.active.Store(false)

	select {
	case <-w.stop:
		return
	default:
	}

	events := make([]syscall.Kevent_t, 8)
	pending := false
	var deadline time.Time
	for {
		var timeout *syscall.Timespec
		if pending {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				pending = false
				w.checkSignature()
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
					pending = false
					w.checkSignature()
				}
				continue
			}
			return
		}
		if n == 0 {
			if pending {
				pending = false
				w.checkSignature()
			}
			continue
		}
		wake := false
		dirChanged := false
		fileChanged := false
		for _, event := range events[:n] {
			if event.Filter == syscall.EVFILT_USER && event.Ident == wakeIdent {
				wake = true
				continue
			}
			if event.Filter != syscall.EVFILT_VNODE {
				continue
			}
			if event.Ident == uint64(dirFD) {
				dirChanged = true
				continue
			}
			if _, ok := watchedFiles[int(event.Ident)]; ok {
				fileChanged = true
			}
		}
		if wake {
			return
		}
		if dirChanged {
			refreshFiles()
		}
		if dirChanged || fileChanged {
			pending = true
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
