package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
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
