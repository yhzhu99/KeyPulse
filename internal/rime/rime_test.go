package rime

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func newTestWatcher(t *testing.T, onCommit func(time.Time, string, int, int, int)) (*Watcher, string, string) {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, "Library", "Application Support", "KeyPulse")
	if err := os.MkdirAll(filepath.Join(home, "Library", "Rime"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	return NewWatcher(home, onCommit), filepath.Join(dir, "rime-events.ndjson"), filepath.Join(dir, "rime-state.json")
}

func eventually(t *testing.T, timeout time.Duration, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestEnsureInstalledMergesExistingPatch(t *testing.T) {
	home := t.TempDir()
	rimeDir := filepath.Join(home, "Library", "Rime")
	if err := os.MkdirAll(rimeDir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(rimeDir, "flypy.custom.yaml")
	original := "patch:\n  schema/name: Existing\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	w := NewWatcher(home, nil)
	if err := w.EnsureInstalled(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Count(text, "patch:") != 1 {
		t.Fatalf("duplicate patch key: %q", text)
	}
	if !strings.Contains(text, processorKey) || !strings.Contains(text, "schema/name: Existing") {
		t.Fatalf("patch was not preserved: %q", text)
	}
	if err := w.EnsureInstalled(); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(path)
	if string(again) != text {
		t.Fatal("EnsureInstalled is not idempotent")
	}
}

func TestConsumeAtomicRenameAndUTF8Counts(t *testing.T) {
	var mu sync.Mutex
	var got []struct{ zh, words, chars int }
	w, eventsPath, _ := newTestWatcher(t, func(_ time.Time, _ string, zh, words, chars int) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, struct{ zh, words, chars int }{zh, words, chars})
	})
	if err := os.WriteFile(eventsPath, []byte(`{"ts":1,"zh":2,"en_words":1,"en_chars":5}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	w.consume()
	mu.Lock()
	if len(got) != 1 || got[0].zh != 2 || got[0].words != 1 || got[0].chars != 5 {
		mu.Unlock()
		t.Fatalf("first event: %+v", got)
	}
	mu.Unlock()
	if _, err := os.Stat(eventsPath); !os.IsNotExist(err) {
		t.Fatalf("event file was not atomically renamed away: %v", err)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(eventsPath), "rime-events.processing.*")); len(leftovers) != 0 {
		t.Fatalf("processing leftovers: %v", leftovers)
	}

	f, err := os.OpenFile(eventsPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"ts":2,"zh":3,"en_words":2,"en_chars":8}` + "\n")
	_ = f.Close()
	w.consume()
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[1].zh != 3 {
		t.Fatalf("incremental event: %+v", got)
	}
}

func TestRestartNoReplayAndStaleProcessingSwept(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "Library", "Application Support", "KeyPulse")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	eventsPath := filepath.Join(dir, "rime-events.ndjson")
	if err := os.WriteFile(eventsPath, []byte(
		`{"ts":1,"zh":2,"en_words":0,"en_chars":0}`+"\n"+
			`{"ts":2,"zh":3,"en_words":1,"en_chars":4}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	count := 0
	first := NewWatcher(home, func(time.Time, string, int, int, int) {
		mu.Lock()
		count++
		mu.Unlock()
	})
	first.Start()
	eventually(t, 2*time.Second, "initial rime events", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return count == 2
	})
	first.Stop()
	if _, err := os.Stat(eventsPath); !os.IsNotExist(err) {
		t.Fatalf("consumed event file still exists: %v", err)
	}

	// Simulate a crash leftover and a fresh process; the old events must not
	// replay and the stale processing file is cleaned up on startup.
	leftover := filepath.Join(dir, "rime-events.processing.99999")
	if err := os.WriteFile(leftover, []byte(`{"ts":3,"zh":9,"en_words":9,"en_chars":9}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	second := NewWatcher(home, func(time.Time, string, int, int, int) {
		mu.Lock()
		count++
		mu.Unlock()
	})
	second.Start()
	eventually(t, 2*time.Second, "stale processing sweep", func() bool {
		_, err := os.Stat(leftover)
		return os.IsNotExist(err)
	})
	time.Sleep(80 * time.Millisecond)
	second.Stop()
	mu.Lock()
	defer mu.Unlock()
	if count != 2 {
		t.Fatalf("restart replayed historical rime events: count=%d", count)
	}
}

func TestKqueueRealtimeEventsAndState(t *testing.T) {
	commits := make(chan int, 4)
	w, eventsPath, statePath := newTestWatcher(t, func(_ time.Time, _ string, zh, _, _ int) {
		commits <- zh
	})
	// Start with an existing state file, then overwrite it in place to verify
	// both directory and file vnode watches wake the watcher.
	if err := os.WriteFile(statePath, []byte(`{"ascii_mode":true,"ts":0}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	w.Start()
	defer w.Stop()
	eventually(t, 2*time.Second, "initial state read", func() bool {
		return w.Status() == StatusConnected && !w.IsChineseMode()
	})
	if err := os.WriteFile(statePath, []byte(`{"ascii_mode":false,"ts":1}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	eventually(t, 2*time.Second, "chinese mode via kqueue", func() bool {
		return w.IsChineseMode() && w.Status() == StatusConnected
	})
	if err := os.WriteFile(eventsPath, []byte(`{"ts":10,"zh":7,"en_words":1,"en_chars":3}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case zh := <-commits:
		if zh != 7 {
			t.Fatalf("zh = %d, want 7", zh)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("kqueue did not trigger rime event consumption in real time")
	}
	if err := os.WriteFile(statePath, []byte(`{"ascii_mode":true,"ts":2}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	eventually(t, 2*time.Second, "ascii mode via kqueue", func() bool {
		return !w.IsChineseMode()
	})
}

func TestReadStateCachesUnchangedMtimeAndSize(t *testing.T) {
	w, _, statePath := newTestWatcher(t, nil)
	original := `{"ascii_mode":true} `  // 20 bytes with trailing space
	alternate := `{"ascii_mode":false}` // same size as original
	if len(original) != len(alternate) {
		t.Fatalf("fixture sizes differ: %d vs %d", len(original), len(alternate))
	}
	if err := os.WriteFile(statePath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	w.consume()
	if w.Status() != StatusConnected || w.IsChineseMode() {
		t.Fatalf("initial state: status=%v chinese=%v", w.Status(), w.IsChineseMode())
	}
	info, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte(alternate), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(statePath, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	w.consume()
	if w.IsChineseMode() {
		t.Fatal("unchanged mtime/size was parsed again")
	}
	future := info.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(statePath, future, future); err != nil {
		t.Fatal(err)
	}
	w.consume()
	if !w.IsChineseMode() {
		t.Fatal("changed state file was not parsed")
	}
}

func TestKeypulseLuaCallbackSignatureAndConnectionCleanup(t *testing.T) {
	script := string(luaScript)
	for _, want := range []string{
		"local option_notifier = function(ctx, name)",
		`if name == "ascii_mode" then`,
		"local last_ascii",
		"local dir_ready",
		`if ctx:get_option("ascii_mode") ~= last_ascii then`,
		"env.__keypulse_option_conn = env.engine.context.option_update_notifier:connect(option_notifier)",
		"env.__keypulse_commit_conn = env.engine.context.commit_notifier:connect(commit_notifier)",
		"env.__keypulse_option_conn:disconnect()",
		"env.__keypulse_commit_conn:disconnect()",
		"if zh == 0 and words == 0 and chars == 0 then",
		"if zh > 0 then",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("keypulse_stats.lua missing %q", want)
		}
	}
	for _, unwanted := range []string{
		"local option_notifier = function(name)",
		"option_update_notifier:disconnect(",
		"commit_notifier:disconnect(",
	} {
		if strings.Contains(script, unwanted) {
			t.Errorf("keypulse_stats.lua still contains obsolete pattern %q", unwanted)
		}
	}
}

func TestReadStateDetectsInodeChangeWithSameSizeAndMtime(t *testing.T) {
	w, _, statePath := newTestWatcher(t, nil)
	original := `{"ascii_mode":true} `  // same length as alternate
	alternate := `{"ascii_mode":false}` // ascii=false => Chinese mode
	if len(original) != len(alternate) {
		t.Fatalf("fixture sizes differ: %d vs %d", len(original), len(alternate))
	}
	if err := os.WriteFile(statePath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	w.consume()
	if w.IsChineseMode() {
		t.Fatal("original state should be English mode")
	}
	info, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	oldStat := info.Sys().(*syscall.Stat_t)

	replacement := statePath + ".replacement"
	if err := os.WriteFile(replacement, []byte(alternate), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(replacement, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	replacementInfo, err := os.Stat(replacement)
	if err != nil {
		t.Fatal(err)
	}
	if replacementInfo.Sys().(*syscall.Stat_t).Ino == oldStat.Ino {
		t.Fatal("fixture replacement reused the same inode")
	}
	if err := os.Rename(replacement, statePath); err != nil {
		t.Fatal(err)
	}
	newInfo, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if newInfo.Size() != info.Size() || newInfo.ModTime().UnixNano() != info.ModTime().UnixNano() {
		t.Fatalf("fixture size/mtime changed: old=%d/%d new=%d/%d",
			info.Size(), info.ModTime().UnixNano(), newInfo.Size(), newInfo.ModTime().UnixNano())
	}
	if newInfo.Sys().(*syscall.Stat_t).Ino == oldStat.Ino {
		t.Fatal("atomic rename did not change inode")
	}
	w.consume()
	if !w.IsChineseMode() {
		t.Fatal("inode change with identical size/mtime was not detected")
	}
}

func TestResolveCommitAppLiveOfflineAndFallback(t *testing.T) {
	now := time.Date(2026, 12, 17, 19, 0, 0, 0, time.Local)
	var gotApps []string
	w, eventsPath, _ := newTestWatcher(t, func(_ time.Time, app string, _, _, _ int) {
		gotApps = append(gotApps, app)
	})
	w.now = func() time.Time { return now }
	w.frontmost = func() string { return "WeChat" }

	// 1) Live commit (2s ago) attributes to frontmost app.
	// 2) Offline commit (5 minutes ago) attributes to explicit Rime source, not launch-time app.
	payload := fmt.Sprintf(
		`{"ts":%d,"zh":5,"en_words":0,"en_chars":0}`+"\n"+
			`{"ts":%d,"zh":12,"en_words":1,"en_chars":4}`+"\n",
		now.Add(-2*time.Second).Unix(),
		now.Add(-5*time.Minute).Unix(),
	)
	if err := os.WriteFile(eventsPath, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	w.consume()
	if len(gotApps) != 2 || gotApps[0] != "WeChat" || gotApps[1] != "Rime 输入" {
		t.Fatalf("apps = %#v, want [WeChat, Rime 输入]", gotApps)
	}

	// 3) Live commit with empty/unknown frontmost app falls back to Rime source.
	w.frontmost = func() string { return "未知应用" }
	gotApps = nil
	if err := os.WriteFile(eventsPath, []byte(fmt.Sprintf(`{"ts":%d,"zh":3,"en_words":0,"en_chars":0}`+"\n", now.Unix())), 0600); err != nil {
		t.Fatal(err)
	}
	w.consume()
	if len(gotApps) != 1 || gotApps[0] != "Rime 输入" {
		t.Fatalf("fallback apps = %#v, want [Rime 输入]", gotApps)
	}
}
