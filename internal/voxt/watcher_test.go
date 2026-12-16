package voxt

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSignatureDetectsDatabaseAndWALChanges(t *testing.T) {
	directory := t.TempDir()
	database := filepath.Join(directory, "voxtnew.db")
	before := Signature(database)
	if before.DBExists || before.WALExists {
		t.Fatalf("empty signature: %+v", before)
	}
	if err := os.WriteFile(database, []byte("db"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(database+"-wal", []byte("wal"), 0600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	after := Signature(database)
	if after.Equal(before) || !after.DBExists || !after.WALExists || after.DBSize != 2 || after.WALSize != 3 {
		t.Fatalf("signature did not change: before=%+v after=%+v", before, after)
	}
	if after.DBModified.IsZero() || after.WALModified.IsZero() {
		t.Fatal("modification timestamps were not captured")
	}
}
