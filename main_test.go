package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
