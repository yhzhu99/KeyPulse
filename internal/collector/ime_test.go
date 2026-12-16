package collector

import (
	"testing"
	"time"
)

func TestIMEEstimatorDoubleSpellingAndCommit(t *testing.T) {
	estimator := NewIMEEstimator()
	at := time.Unix(100, 0)
	for _, key := range []string{"n", "i", "h", "a", "o"} {
		if got := estimator.Estimate(IMEInput{Key: key, IME: true, At: at}); got != 0 {
			t.Fatalf("letter %q returned %d", key, got)
		}
		at = at.Add(10 * time.Millisecond)
	}
	if got := estimator.Estimate(IMEInput{Key: " ", IME: true, At: at}); got != 3 {
		t.Fatalf("commit estimate=%d, want 3", got)
	}
	if estimator.PendingLetters() != 0 {
		t.Fatal("pending letters were not cleared")
	}
}

func TestIMEEstimatorCancelsOnShortcutTimeoutAndUnicode(t *testing.T) {
	estimator := NewIMEEstimator()
	at := time.Unix(100, 0)
	estimator.Estimate(IMEInput{Key: "n", IME: true, At: at})
	if got := estimator.Estimate(IMEInput{Key: "c", IME: true, Cmd: true, At: at.Add(10 * time.Millisecond)}); got != 0 || estimator.PendingLetters() != 0 {
		t.Fatalf("shortcut did not reset: got=%d pending=%d", got, estimator.PendingLetters())
	}
	estimator.Estimate(IMEInput{Key: "n", IME: true, At: at})
	if got := estimator.Estimate(IMEInput{Key: "n", IME: true, UnicodeCount: 2, At: at.Add(3 * time.Second)}); got != 0 || estimator.PendingLetters() != 1 {
		t.Fatalf("timeout state: got=%d pending=%d", got, estimator.PendingLetters())
	}
	if got := estimator.Estimate(IMEInput{Key: "é", IME: true, UnicodeCount: 1, At: at.Add(3*time.Second + time.Millisecond)}); got != 1 {
		t.Fatalf("unicode estimate=%d", got)
	}
}

func TestIMEEstimatorDoesNotCountEmptyChineseCommits(t *testing.T) {
	estimator := NewIMEEstimator()
	at := time.Unix(200, 0)
	for _, key := range []string{" ", "回车", "Enter"} {
		if got := estimator.Estimate(IMEInput{Key: key, IME: true, At: at}); got != 0 {
			t.Fatalf("empty commit %q estimated as %d", key, got)
		}
		at = at.Add(10 * time.Millisecond)
	}
	if got := estimator.Estimate(IMEInput{Key: "1", IME: true, At: at}); got != 1 {
		t.Fatalf("digit selection estimated as %d", got)
	}
}

func TestEstimateDoesNotCountModifiedShortcutAsCharacters(t *testing.T) {
	for _, event := range []KeyEvent{
		{Printable: true, Cmd: true},
		{Printable: true, Ctrl: true},
		{Printable: true, Alt: true},
	} {
		if got := Estimate(event); got != 0 {
			t.Fatalf("modified key estimated as %d", got)
		}
	}
}
