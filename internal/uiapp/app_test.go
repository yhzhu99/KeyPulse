package uiapp

import (
	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/store"
	"path/filepath"
	"testing"
)

func TestOnSyncCallback(t *testing.T) {
	s, err := store.New(filepath.Join(t.TempDir(), "stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	called := false
	a := New(s)
	a.OnSync = func() (string, error) {
		called = true
		return "同步完成", nil
	}
	tt := ui.NewTester(a.View, 960, 680)
	if err := tt.Click("同步 Voxt"); err != nil {
		t.Fatal(err)
	}
	if !called || a.SyncMessage != "同步完成" {
		t.Fatalf("callback=%v message=%q", called, a.SyncMessage)
	}
}

func TestHeadlessDashboard(t *testing.T) {
	s, e := store.New(filepath.Join(t.TempDir(), "stats.json"))
	if e != nil {
		t.Fatal(e)
	}
	a := New(s)
	tt := ui.NewTester(a.View, 960, 680)
	if !tt.HasText("KeyPulse") || !tt.HasText("今日键盘") || !tt.HasText("过去一年") {
		t.Fatalf("dashboard texts: %v", tt.Texts())
	}
	if e := tt.Click("Voxt 语音"); e != nil {
		t.Fatal(e)
	}
	if a.Metric != "Voxt 语音" {
		t.Fatal(a.Metric)
	}
}
