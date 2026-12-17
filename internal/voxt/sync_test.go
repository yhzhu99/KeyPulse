package voxt

import (
	"context"
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/yhzhu99/KeyPulse/internal/store"
)

func TestSyncReadOnlyAndDedup(t *testing.T) {
	p := filepath.Join(t.TempDir(), "v.db")
	if runtime.GOOS != "darwin" {
		t.Skip("SQLite bridge is macOS-specific")
	}
	fixture := `CREATE TABLE history (id TEXT, created_at INTEGER, app_name TEXT, result TEXT, raw_text TEXT, audio_ms INTEGER, status TEXT); INSERT INTO history VALUES ('a', 1700000000000, '编辑器', '你好 世界', '', 1500, 'done'), ('b', 1700000001000, '终端', '', 'abc', 0, 'failed');`
	if output, err := exec.Command("sqlite3", p, fixture).CombinedOutput(); err != nil {
		t.Fatalf("create fixture: %v: %s", err, output)
	}
	beforeBytes, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	beforeHash := sha256.Sum256(beforeBytes)

	s, _ := store.New(filepath.Join(t.TempDir(), "s.json"))
	r, e := New(p).Sync(context.Background(), s)
	if e != nil {
		t.Fatal(e)
	}
	if r.Rows != 1 || r.Added != 1 || r.Characters != 4 {
		t.Fatalf("%+v", r)
	}
	r, e = New(p).Sync(context.Background(), s)
	if e != nil || r.Added != 0 {
		t.Fatalf("%+v %v", r, e)
	}
	afterBytes, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(afterBytes) != beforeHash {
		t.Fatal("read-only sync modified source sqlite database")
	}
}

func TestSyncAppBundleAndVoiceFallback(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("SQLite bridge is macOS-specific")
	}
	p := filepath.Join(t.TempDir(), "v2.db")
	fixture := `CREATE TABLE history (id TEXT, created_at INTEGER, app_name TEXT, app_bundle TEXT, result TEXT, raw_text TEXT, audio_ms INTEGER, status TEXT);
INSERT INTO history VALUES
  ('r1', 1700000000000, '', 'com.microsoft.edgemac', '测试内容', '', 1200, 'done'),
  ('r2', 1700000001000, '', '', '语音备忘', '', 800, 'done'),
  ('r3', 1700000002000, '', 'dev.example.CustomApp', '你好', '', 500, 'done');`
	if output, err := exec.Command("sqlite3", p, fixture).CombinedOutput(); err != nil {
		t.Fatalf("create fixture: %v: %s", err, output)
	}
	s, _ := store.New(filepath.Join(t.TempDir(), "s.json"))
	r, err := New(p).Sync(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != 3 {
		t.Fatalf("added = %d, want 3", r.Added)
	}
	snap := s.Snapshot()
	if snap.Apps["Microsoft Edge"].VoiceZh != 4 {
		t.Fatalf("bundle mapping failed: %+v", snap.Apps)
	}
	if snap.Apps[store.AppSourceVoxt].VoiceZh != 4 {
		t.Fatalf("empty app fallback failed: %+v", snap.Apps)
	}
	if snap.Apps["CustomApp"].VoiceZh != 2 {
		t.Fatalf("generic bundle fallback failed: %+v", snap.Apps)
	}
	if _, bad := snap.Apps["未知应用"]; bad {
		t.Fatalf("unexpected 未知应用 bucket: %+v", snap.Apps)
	}
}
