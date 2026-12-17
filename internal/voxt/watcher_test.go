package voxt

import (
	"context"
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yhzhu99/KeyPulse/internal/store"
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
	if watcher.Status() != StatusMissing {
		t.Fatalf("missing dir status = %v, want StatusMissing", watcher.Status())
	}
}

func TestSignatureDetectsSHMAndInodeReplacement(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "voxtnew.db")
	if err := os.WriteFile(db, []byte("aaaa"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(db+"-shm", []byte("1234"), 0600); err != nil {
		t.Fatal(err)
	}
	before := Signature(db)
	if !before.SHMExists {
		t.Fatalf("missing SHM in signature: %+v", before)
	}
	// Replace DB with same size & identical mtime via atomic rename -> inode must change signature.
	info, err := os.Stat(db)
	if err != nil {
		t.Fatal(err)
	}
	tmp := db + ".new"
	if err := os.WriteFile(tmp, []byte("bbbb"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(tmp, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, db); err != nil {
		t.Fatal(err)
	}
	after := Signature(db)
	if runtime.GOOS == "darwin" && after.Equal(before) {
		t.Fatalf("inode replacement with identical size/mtime not detected: before=%+v after=%+v", before, after)
	}
}

func TestWatcherRealtimeSQLiteWALCommitsCheckpointAndNoSelfLoop(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("SQLite WAL kqueue test is macOS-specific")
	}
	dir := t.TempDir()
	db := filepath.Join(dir, "voxtnew.db")
	initSQL := `PRAGMA journal_mode=WAL;
CREATE TABLE history (id TEXT, created_at INTEGER, app_name TEXT, app_bundle TEXT, result TEXT, raw_text TEXT, audio_ms INTEGER, status TEXT);`
	if out, err := exec.Command("sqlite3", db, initSQL).CombinedOutput(); err != nil {
		t.Fatalf("init sqlite WAL db: %v: %s", err, out)
	}

	st, err := store.New(filepath.Join(t.TempDir(), "stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	syncer := New(db)
	var syncCalls atomic.Int32
	synced := make(chan Result, 16)
	watcher := NewWatcher(db, func(_ FileSignature) {
		syncCalls.Add(1)
		res, err := syncer.Sync(context.Background(), st)
		if err == nil {
			synced <- res
		}
	})
	watcher.Start()
	defer watcher.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for watcher.Status() != StatusWatching && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if watcher.Status() != StatusWatching {
		t.Fatalf("watcher status = %v, want StatusWatching", watcher.Status())
	}

	// 1) Insert first voice commit into WAL -> must auto-sync promptly (~250ms debounce).
	sql1 := `INSERT INTO history VALUES ('v1', 1797505000000, 'Rex', 'dev.rex', '语音自动同步测试', '', 2000, 'done');`
	if out, err := exec.Command("sqlite3", db, sql1).CombinedOutput(); err != nil {
		t.Fatalf("insert v1: %v: %s", err, out)
	}
	select {
	case res := <-synced:
		if res.Added != 1 {
			t.Fatalf("v1 added = %d, want 1", res.Added)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for realtime WAL auto-sync (v1)")
	}

	// Verify read-only sync did not trigger a self-looping re-sync.
	callsAfterV1 := syncCalls.Load()
	time.Sleep(500 * time.Millisecond)
	if got := syncCalls.Load(); got != callsAfterV1 {
		t.Fatalf("read-only sync caused self-loop: calls %d -> %d", callsAfterV1, got)
	}

	// 2) Truncate WAL via checkpoint and insert second voice commit -> must still auto-sync!
	sql2 := `PRAGMA wal_checkpoint(TRUNCATE);
INSERT INTO history VALUES ('v2', 1797505010000, 'WeChat', 'com.tencent.xinWeChat', '第二条语音', '', 1500, 'done');`
	if out, err := exec.Command("sqlite3", db, sql2).CombinedOutput(); err != nil {
		t.Fatalf("checkpoint + insert v2: %v: %s", err, out)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st.Snapshot().VoxtIDs["v2"] {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !st.Snapshot().VoxtIDs["v2"] {
		t.Fatal("timed out waiting for post-checkpoint WAL auto-sync (v2)")
	}

	// 3) Confirm direct read-only Sync does not alter voxtnew.db bytes.
	beforeBytes, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}
	beforeHash := sha256.Sum256(beforeBytes)
	if _, err := syncer.Sync(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	afterBytes, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(afterBytes) != beforeHash {
		t.Fatal("read-only Sync modified voxtnew.db")
	}
}
