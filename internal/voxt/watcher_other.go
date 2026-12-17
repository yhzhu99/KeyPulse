//go:build !darwin

package voxt

func (w *Watcher) watchLoop() {
	w.active.Store(true)
	<-w.stop
}

func (w *Watcher) triggerStop() {}
