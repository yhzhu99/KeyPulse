package voxt

import (
	"context"
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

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

func TestSyncBackfillsLegacyPerDayVoiceAppsWithoutDoubleCounting(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("SQLite bridge is macOS-specific")
	}
	p := filepath.Join(t.TempDir(), "v3.db")
	// 1700000000000 ms -> local date for row 1, +86400000 -> next day for row 2
	fixture := `CREATE TABLE history (id TEXT, created_at INTEGER, app_name TEXT, app_bundle TEXT, result TEXT, raw_text TEXT, audio_ms INTEGER, status TEXT);
INSERT INTO history VALUES
  ('old-1', 1700000000000, 'Rex', 'com.superlogical.rex', '你好 world', '', 1500, 'done'),
  ('old-2', 1700086400000, 'WeChat', 'com.tencent.xinWeChat', '测试', '', 900, 'done');`
	if output, err := exec.Command("sqlite3", p, fixture).CombinedOutput(); err != nil {
		t.Fatalf("create fixture: %v: %s", err, output)
	}

	// Write a legacy v2 stats.json where old-1 and old-2 were already synced before DayStats.Apps existed.
	statsPath := filepath.Join(t.TempDir(), "stats.json")
	d1 := time.UnixMilli(1700000000000).Local().Format("2006-01-02")
	d2 := time.UnixMilli(1700086400000).Local().Format("2006-01-02")
	legacyJSON := `{
  "version": 2,
  "days": {
    "` + d1 + `": {"voice_zh": 2, "voice_en_words": 1, "audio_ms": 1500},
    "` + d2 + `": {"voice_zh": 2, "voice_en_words": 0, "audio_ms": 900}
  },
  "shortcuts": {},
  "apps": {
    "Rex": {"voice_zh": 2, "voice_en_words": 1},
    "WeChat": {"voice_zh": 2, "voice_en_words": 0}
  },
  "voxt_ids": {"old-1": true, "old-2": true}
}`
	if err := os.WriteFile(statsPath, []byte(legacyJSON), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := store.New(statsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !s.NeedsVoiceAppBackfill() {
		t.Fatal("legacy stats should require voice app backfill")
	}
	res, err := New(p).Sync(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 0 {
		t.Fatalf("backfill must not double-count existing rows: added=%d", res.Added)
	}
	if s.NeedsVoiceAppBackfill() {
		t.Fatal("backfill flag should be marked complete")
	}
	snap := s.Snapshot()
	if snap.Apps["Rex"].VoiceZh != 2 || snap.Apps["Rex"].AudioMS != 1500 {
		t.Fatalf("global Rex backfill mismatch: %+v", snap.Apps["Rex"])
	}
	if snap.Apps["WeChat"].VoiceZh != 2 || snap.Apps["WeChat"].AudioMS != 900 {
		t.Fatalf("global WeChat backfill mismatch: %+v", snap.Apps["WeChat"])
	}
	// Check total voice across days remained unchanged.
	totalVoice := 0
	foundPerDayApp := false
	for _, day := range snap.Days {
		totalVoice += day.VoiceTotal()
		if day.Apps["Rex"].VoiceZh == 2 && day.Apps["Rex"].AudioMS == 1500 {
			foundPerDayApp = true
		}
	}
	if totalVoice != 5 {
		t.Fatalf("totalVoice = %d, want 5 (no double counting)", totalVoice)
	}
	if !foundPerDayApp {
		t.Fatalf("expected backfilled per-day Rex app stats in days: %+v", snap.Days)
	}
}
