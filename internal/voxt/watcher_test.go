package voxt

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSignatureDetectsDatabaseAndWALChanges(t *testing.T) {
	directory := t.TempDir()
	database := filepath.Join(directory, "voxtnew.db")
	before := Signature(database)
	if before.DBExists || before.WALExists {
		t.Fatalf("empty signature: %+v", before)
	}
	if err := os.WriteFile(database, []byte("db"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(database+"-wal", []byte("wal"), 0600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	after := Signature(database)
	if after.Equal(before) || !after.DBExists || !after.WALExists || after.DBSize != 2 || after.WALSize != 3 {
		t.Fatalf("signature did not change: before=%+v after=%+v", before, after)
	}
	if after.DBModified.IsZero() || after.WALModified.IsZero() {
		t.Fatal("modification timestamps were not captured")
	}
}

func TestWatcherKqueueDebounceAndSignatureFilter(t *testing.T) {
	directory := t.TempDir()
	database := filepath.Join(directory, "voxtnew.db")
	changes := make(chan FileSignature, 8)
	watcher := NewWatcher(database, func(signature FileSignature) { changes <- signature })
	watcher.Start()
	defer watcher.Stop()
	deadline := time.Now().Add(2 * time.Second)
	for !watcher.Active() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !watcher.Active() {
		t.Fatal("voxt watcher did not become active")
	}

	if err := os.WriteFile(database, []byte("db"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(database+"-wal", []byte("wal"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case signature := <-changes:
		t.Fatalf("debounce fired immediately: %+v", signature)
	case <-time.After(120 * time.Millisecond):
	}
	var signature FileSignature
	select {
	case signature = <-changes:
	case <-time.After(2 * time.Second):
		t.Fatal("voxt watcher did not report database change")
	}
	if !signature.DBExists || signature.DBSize != 2 || !signature.WALExists || signature.WALSize != 3 {
		t.Fatalf("unexpected signature: %+v", signature)
	}
	select {
	case extra := <-changes:
		t.Fatalf("debounce emitted duplicate callback: %+v", extra)
	case <-time.After(200 * time.Millisecond):
	}

	// Unrelated directory churn must not open or signal the database.
	if err := os.WriteFile(filepath.Join(directory, "unrelated.tmp"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case extra := <-changes:
		t.Fatalf("unrelated file triggered callback: %+v", extra)
	case <-time.After(700 * time.Millisecond):
	}

	if err := os.WriteFile(database+"-wal", []byte("wal2"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case signature = <-changes:
		if signature.WALSize != 4 {
			t.Fatalf("wal change signature: %+v", signature)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("voxt watcher did not report WAL change")
	}
}

func TestWatcherMissingDirectoryStopsCleanly(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "missing")
	watcher := NewWatcher(filepath.Join(directory, "voxtnew.db"), nil)
	watcher.Start()
	time.Sleep(80 * time.Millisecond)
	if watcher.Active() {
		t.Fatal("watcher became active for a missing directory")
	}
	done := make(chan struct{})
	go func() {
		watcher.Stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stopping watcher with missing directory hung")
	}
}
