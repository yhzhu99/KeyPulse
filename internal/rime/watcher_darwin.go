//go:build darwin

package rime

import "syscall"

func (w *Watcher) watchLoop() {
	dirFD, err := syscall.Open(w.dir, syscall.O_EVTONLY, 0)
	if err != nil {
		<-w.stop
		return
	}
	defer syscall.Close(dirFD)
	kq, err := syscall.Kqueue()
	if err != nil {
		<-w.stop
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
		<-w.stop
		return
	}
	w.setWake(kq, wakeIdent)
	defer w.clearWake()

	watchedFiles := make(map[int]struct{})
	closeFiles := func() {
		for fd := range watchedFiles {
			_ = syscall.Close(fd)
		}
		watchedFiles = make(map[int]struct{})
	}
	refreshFiles := func() {
		closeFiles()
		for _, path := range []string{w.events, w.state} {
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

	// Arm the watches before the initial scan so nothing written during
	// startup is missed.
	w.consume()
	refreshFiles()
	select {
	case <-w.stop:
		return
	default:
	}

	events := make([]syscall.Kevent_t, 8)
	for {
		n, err := syscall.Kevent(kq, nil, events, nil)
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			return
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
			w.consume()
			// Consuming renames/removes rime-events.ndjson; refresh the
			// file watches for the next commit.
			refreshFiles()
		}
		select {
		case <-w.stop:
			return
		default:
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
