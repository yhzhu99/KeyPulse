package collector

import (
	"strings"
	"time"
)

// IMEInput is the privacy-safe keyboard signal used by IMEEstimator.
// UnicodeCount contains only a count, never the committed text.
type IMEInput struct {
	Key          string
	IME          bool
	UnicodeCount int
	Cmd          bool
	Ctrl         bool
	Alt          bool
	Secure       bool
	At           time.Time
}

// IMEEstimator turns Chinese IME key bursts into an honest keyboard estimate.
// It intentionally keeps only a short numeric state and never stores text.
type IMEEstimator struct {
	pendingLetters int
	lastAt         time.Time
	timeout        time.Duration
}

func NewIMEEstimator() *IMEEstimator {
	return &IMEEstimator{timeout: 2 * time.Second}
}

func (estimator *IMEEstimator) Reset() {
	estimator.pendingLetters = 0
	estimator.lastAt = time.Time{}
}

func (estimator *IMEEstimator) PendingLetters() int {
	return estimator.pendingLetters
}

func (estimator *IMEEstimator) Estimate(input IMEInput) int {
	at := input.At
	if at.IsZero() {
		at = time.Now()
	}
	if !estimator.lastAt.IsZero() && at.Sub(estimator.lastAt) > estimator.timeout {
		estimator.Reset()
	}
	estimator.lastAt = at

	if input.Secure || input.Cmd || input.Ctrl || input.Alt {
		estimator.Reset()
		return 0
	}
	if !input.IME {
		estimator.Reset()
		if input.UnicodeCount > 0 {
			return input.UnicodeCount
		}
		return 0
	}

	key := strings.TrimSpace(input.Key)
	if isASCIIIMELetter(key) {
		estimator.pendingLetters++
		return 0
	}
	if input.UnicodeCount > 0 {
		count := input.UnicodeCount
		estimator.Reset()
		return count
	}
	if isIMECommitKey(input.Key) {
		count := 0
		if estimator.pendingLetters > 0 {
			count = (estimator.pendingLetters + 1) / 2
		} else if isIMEDigit(input.Key) {
			count = 1
		}
		estimator.Reset()
		return count
	}
	if key == "Esc" || key == "Escape" || key == "删除" {
		estimator.Reset()
	}
	return 0
}

func isASCIIIMELetter(key string) bool {
	return len(key) == 1 && ((key[0] >= 'a' && key[0] <= 'z') || (key[0] >= 'A' && key[0] <= 'Z'))
}

func isIMECommitKey(key string) bool {
	return key == " " || key == "空格" || key == "回车" || key == "Enter" || isIMEDigit(key)
}

func isIMEDigit(key string) bool {
	return len(key) == 1 && key[0] >= '0' && key[0] <= '9'
}
