package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yhzhu99/KeyPulse/internal/store"
	"github.com/yhzhu99/KeyPulse/internal/uiapp"
)

func TestTrayTitle(t *testing.T) {
	for _, test := range []struct {
		output int
		want   string
	}{
		{0, " 0字词"},
		{999, " 999字词"},
		{1000, " 1.0k"},
		{1250, " 1.2k"},
	} {
		if got := trayTitle(test.output); got != test.want {
			t.Fatalf("trayTitle(%d) = %q, want %q", test.output, got, test.want)
		}
	}
	if got := trayDisplayTitle(120, false); got != " 120字词" {
		t.Fatalf("trayDisplayTitle(120, false) = %q", got)
	}
	if got := trayDisplayTitle(120, true); got != " 120字词 · 待授权" {
		t.Fatalf("trayDisplayTitle(120, true) = %q", got)
	}
}

func TestAcquireLockUsesKernelLockAndPID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keypulse.lock")
	first, err := acquireLockAt(path)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseLock(first)
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(contents), "\n") || string(contents) == "\n" {
		t.Fatalf("lock does not contain a PID: %q", contents)
	}
	second, err := acquireLockAt(path)
	if err == nil {
		releaseLock(second)
		t.Fatal("second process acquired the lock")
	}
	if !strings.Contains(err.Error(), "已在运行") {
		t.Fatalf("unexpected lock error: %v", err)
	}
}

func TestRefreshSchedulerLeadingTrailingAndForce(t *testing.T) {
	var mu sync.Mutex
	var firings []int
	state := 1
	scheduler := newRefreshScheduler(100*time.Millisecond, func() {
		mu.Lock()
		firings = append(firings, state)
		mu.Unlock()
	})
	defer scheduler.Stop()

	start := time.Now()
	scheduler.Request(false)
	mu.Lock()
	if len(firings) != 1 || firings[0] != 1 {
		mu.Unlock()
		t.Fatalf("leading refresh missing: %v", firings)
	}
	state = 2
	scheduler.Request(false)
	state = 3
	scheduler.Request(false)
	state = 4
	scheduler.Request(false)
	mu.Unlock()
	time.Sleep(160 * time.Millisecond)
	mu.Lock()
	if len(firings) != 2 || firings[1] != 4 {
		mu.Unlock()
		t.Fatalf("trailing refresh did not coalesce latest state: %v", firings)
	}
	mu.Unlock()
	if elapsed := time.Since(start); elapsed < 90*time.Millisecond {
		t.Fatalf("trailing refresh fired too early: %v", elapsed)
	}
	time.Sleep(120 * time.Millisecond)
	mu.Lock()
	if len(firings) != 2 {
		mu.Unlock()
		t.Fatalf("idle scheduler fired extra refreshes: %v", firings)
	}
	state = 5
	mu.Unlock()
	scheduler.Request(true)
	mu.Lock()
	if len(firings) != 3 || firings[2] != 5 {
		mu.Unlock()
		t.Fatalf("force refresh missing: %v", firings)
	}
	state = 6
	mu.Unlock()
	scheduler.Request(false)
	mu.Lock()
	state = 7
	mu.Unlock()
	scheduler.Request(true)
	mu.Lock()
	afterForce := len(firings)
	if firings[afterForce-1] != 7 {
		mu.Unlock()
		t.Fatalf("force refresh used stale state: %v", firings)
	}
	mu.Unlock()
	time.Sleep(150 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(firings) != afterForce {
		t.Fatalf("force request left a trailing refresh behind: %v", firings)
	}
}

func TestVoxtStatusAndResumeCatchUpSync(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("SQLite WAL sync is macOS-specific")
	}
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "voxtnew.db")
	st, err := store.New(filepath.Join(t.TempDir(), "stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := &runtimeApp{
		statistics: st,
		dashboard:  uiapp.New(st),
		voxtPath:   dbPath,
	}
	app.refreshScheduler = newRefreshScheduler(20*time.Millisecond, func() {})
	defer app.refreshScheduler.Stop()

	// Before DB exists, status must report 未检测到 (never hardcoded 正常).
	if got := app.voxtStatus(); got != "未检测到" {
		t.Fatalf("missing db voxtStatus = %q, want 未检测到", got)
	}

	initSQL := `PRAGMA journal_mode=WAL;
CREATE TABLE history (id TEXT, created_at INTEGER, app_name TEXT, app_bundle TEXT, result TEXT, raw_text TEXT, audio_ms INTEGER, status TEXT);`
	if out, err := exec.Command("sqlite3", dbPath, initSQL).CombinedOutput(); err != nil {
		t.Fatalf("init db: %v: %s", err, out)
	}
	app.startVoxtWatcher()
	defer app.stopVoxtWatcher()

	deadline := time.Now().Add(2 * time.Second)
	for app.voxtStatus() != "正常" && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if got := app.voxtStatus(); got != "正常" {
		t.Fatalf("active watcher voxtStatus = %q, want 正常", got)
	}

	// Pause tracking, write a new voice record while paused -> must NOT sync yet.
	app.togglePaused()
	if !app.dashboard.IsPaused() {
		t.Fatal("expected paused state")
	}
	sqlInsert := `INSERT INTO history VALUES ('paused-row-1', 1797505500000, 'Rex', 'dev.rex', '暂停期间的语音', '', 1200, 'done');`
	if out, err := exec.Command("sqlite3", dbPath, sqlInsert).CombinedOutput(); err != nil {
		t.Fatalf("insert paused row: %v: %s", err, out)
	}
	time.Sleep(450 * time.Millisecond)
	if st.Snapshot().VoxtIDs["paused-row-1"] {
		t.Fatal("synced voice row while paused")
	}

	// Resume tracking -> togglePaused must immediately catch up the missed voice record!
	app.togglePaused()
	if app.dashboard.IsPaused() {
		t.Fatal("expected resumed state")
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st.Snapshot().VoxtIDs["paused-row-1"] {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !st.Snapshot().VoxtIDs["paused-row-1"] {
		t.Fatal("resuming from pause did not catch up missed Voxt record")
	}
}
