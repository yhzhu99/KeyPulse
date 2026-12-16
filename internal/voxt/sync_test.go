package voxt

import (
	"context"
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
}
