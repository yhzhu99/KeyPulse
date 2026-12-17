//go:build !darwin

package voxt

import "os"

func fileInode(os.FileInfo) uint64 { return 0 }

func (w *Watcher) watchLoop() {
	w.active.Store(true)
	defer w.active.Store(false)
	<-w.stop
}

func (w *Watcher) triggerStop() {}
