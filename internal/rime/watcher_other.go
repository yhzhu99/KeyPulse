//go:build !darwin

package rime

func (w *Watcher) watchLoop() {
	w.consume()
	<-w.stop
}

func (w *Watcher) triggerStop() {}
