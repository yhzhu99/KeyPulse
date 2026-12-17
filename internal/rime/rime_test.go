package rime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestWatcher(t *testing.T) (*Watcher, string) {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, "Library", "Application Support", "KeyPulse")
	if err := os.MkdirAll(filepath.Join(home, "Library", "Rime"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	return NewWatcher(home, nil), filepath.Join(dir, "rime-events.ndjson")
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

func TestConsumeIncrementalAndUTF8Counts(t *testing.T) {
	w, path := newTestWatcher(t)
	var got []struct{ zh, words, chars int }
	w.onCommit = func(_ time.Time, _ string, zh, words, chars int) {
		got = append(got, struct{ zh, words, chars int }{zh, words, chars})
	}
	if err := os.WriteFile(path, []byte(`{"ts":1,"zh":2,"en_words":1,"en_chars":5}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	w.consume()
	if len(got) != 1 || got[0].zh != 2 || got[0].words != 1 || got[0].chars != 5 {
		t.Fatalf("first event: %+v", got)
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	_, _ = f.WriteString(`{"ts":2,"zh":3,"en_words":2,"en_chars":8}` + "\n")
	_ = f.Close()
	w.consume()
	if len(got) != 2 || got[1].zh != 3 {
		t.Fatalf("incremental event: %+v", got)
	}
}

func TestConsumeResetsAfterExternalTruncateAndCompactsLargeFile(t *testing.T) {
	w, path := newTestWatcher(t)
	count := 0
	w.onCommit = func(_ time.Time, _ string, _, _, _ int) { count++ }
	if err := os.WriteFile(path, []byte(`{"ts":1,"zh":1}`+"\n"+`{"ts":1,"zh":1}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	w.consume()
	if err := os.WriteFile(path, []byte(`{"ts":2,"zh":2}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	w.consume()
	if count != 3 {
		t.Fatalf("external truncate was not reread: %d", count)
	}
	large := strings.Repeat(`{"ts":3,"zh":1}`+"\n", 5000)
	if err := os.WriteFile(path, []byte(large), 0600); err != nil {
		t.Fatal(err)
	}
	w.offset, w.lastSig = 0, fileSig{}
	w.consume()
	info, _ := os.Stat(path)
	if info.Size() != 0 || w.offset != 0 {
		t.Fatalf("large event log not compacted: size=%d offset=%d", info.Size(), w.offset)
	}
}
