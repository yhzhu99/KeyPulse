//go:build !darwin

package voxt

import (
	"context"
	"errors"

	"github.com/yhzhu99/KeyPulse/internal/store"
)

func syncSQLite(ctx context.Context, path string, destination *store.Store) (Result, error) {
	return Result{}, errors.New("Voxt 只读同步仅支持 macOS")
}

var _ *store.Store
