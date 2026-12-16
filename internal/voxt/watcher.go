package voxt

import (
	"os"
	"path/filepath"
	"time"
)

// FileSignature is the inexpensive change signal for the live database and WAL.
type FileSignature struct {
	DBExists    bool
	DBSize      int64
	DBModified  time.Time
	WALExists   bool
	WALSize     int64
	WALModified time.Time
}

func Signature(path string) FileSignature {
	return FileSignature{
		DBExists:    exists(path),
		DBSize:      size(path),
		DBModified:  modified(path),
		WALExists:   exists(path + "-wal"),
		WALSize:     size(path + "-wal"),
		WALModified: modified(path + "-wal"),
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func size(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func modified(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

func (signature FileSignature) Equal(other FileSignature) bool {
	return signature == other
}

func (syncer *Syncer) Signature() FileSignature {
	return Signature(filepath.Clean(syncer.Path))
}
