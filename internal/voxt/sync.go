package voxt

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yhzhu99/KeyPulse/internal/store"
)

type Syncer struct {
	Path string
}

type Result struct {
	Rows       int
	Added      int
	Characters int
	AudioMS    int64
}

func DefaultPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "VoxtNew", "voxtnew.db")
}

func New(path string) *Syncer {
	if path == "" {
		path = DefaultPath()
	}
	return &Syncer{Path: path}
}

func (syncer *Syncer) Sync(ctx context.Context, destination *store.Store) (Result, error) {
	if _, err := os.Stat(syncer.Path); err != nil {
		return Result{}, err
	}
	return syncSQLite(ctx, syncer.Path, destination)
}

func (syncer *Syncer) String() string {
	return fmt.Sprintf("VoxtNew: %s", syncer.Path)
}
