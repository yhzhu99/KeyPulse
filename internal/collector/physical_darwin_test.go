//go:build darwin

package collector

import (
	"testing"
)

type wordCall struct {
	app    string
	counts WordCounts
}

type recordingSink struct {
	keyboards   []KeyEvent
	shortcuts   []ShortcutEvent
	words       []wordCall
	permissions []bool
}

func (s *recordingSink) Keyboard(event KeyEvent)      { s.keyboards = append(s.keyboards, event) }
func (s *recordingSink) Shortcut(event ShortcutEvent) { s.shortcuts = append(s.shortcuts, event) }
func (s *recordingSink) PermissionRequired(required bool) {
	s.permissions = append(s.permissions, required)
}
func (s *recordingSink) WordCounts(app string, counts WordCounts) {
	s.words = append(s.words, wordCall{app: app, counts: counts})
}

func TestModifierPressEdgeAndRelease(t *testing.T) {
	const (
		leftShift  = 0x00000002
		rightShift = 0x00000004
		leftCmd    = 0x00000008
		leftAlt    = 0x00000020
		command    = 0x00100000
		alphaShift = 0x00010000
		secondary  = 0x00800000
	)
	cases := []struct {
		name     string
		previous uint64
		current  uint64
		want     bool
	}{
		{"shift press", 0, leftShift, true},
		{"shift release", leftShift, 0, false},
		{"second shift press", leftShift, leftShift | rightShift, true},
		{"release one held shift", leftShift | rightShift, rightShift, false},
		{"cmd press", 0, leftCmd, true},
		{"cmd release", leftCmd, 0, false},
		{"generic fallback cmd press", 0, command, true},
		{"generic fallback release", command, 0, false},
		{"caps lock on", 0, alphaShift, true},
		{"caps lock off toggle", alphaShift, 0, true},
		{"fn press", 0, secondary, true},
		{"fn release", secondary, 0, false},
		{"unrelated flag change", leftAlt, leftAlt, false},
	}
	for _, test := range cases {
		if got := modifierPressEdge(test.previous, test.current); got != test.want {
			t.Errorf("%s: modifierPressEdge(%#x, %#x) = %v, want %v", test.name, test.previous, test.current, got, test.want)
		}
	}
}

func TestMediaKeyPressParsing(t *testing.T) {
	cases := []struct {
		subtype int64
		data1   int64
		want    bool
	}{
		{8, 0x0A00, true},
		{8, 0x0A01, false},
		{8, 0x0B00, false},
		{7, 0x0A00, false},
		{16, 0x0A00, false},
	}
	for _, test := range cases {
		if got := mediaKeyIsPress(test.subtype, test.data1); got != test.want {
			t.Errorf("mediaKeyIsPress(%d, %#x) = %v, want %v", test.subtype, test.data1, got, test.want)
		}
	}
}

func TestKeyDownAutorepeatFilteringAndBackspaceCorrection(t *testing.T) {
	sink := &recordingSink{}
	collector := New(sink)

	collector.handleKeyDown(0, 0, false, false, false, false, true, 1, 1, 0, "A", "Editor")
	if len(sink.keyboards) != 1 || sink.keyboards[0].EnChars != 1 {
		t.Fatalf("normal letter: %+v", sink.keyboards)
	}
	// Autorepeat of a regular key is ignored for keystrokes, shortcuts and words.
	collector.handleKeyDown(11, commandFlagValue, true, false, false, false, true, 1, 1, 0, "B", "Editor")
	if len(sink.keyboards) != 1 || len(sink.shortcuts) != 0 {
		t.Fatalf("autorepeat was counted: keyboards=%+v shortcuts=%+v", sink.keyboards, sink.shortcuts)
	}
	collector.handleKeyDown(0, 0, false, false, false, false, true, 1, 1, 0, "B", "Editor")
	collector.handleKeyDown(49, 0, false, false, false, false, false, 0, 4, 0, " ", "Editor")
	if len(sink.keyboards) != 3 || sink.keyboards[2].EnWords != 1 {
		t.Fatalf("word was split or missing: %+v", sink.keyboards)
	}

	// Holding backspace does not count keystrokes, but still corrects the word.
	backspaceSink := &recordingSink{}
	backspace := New(backspaceSink)
	backspace.handleKeyDown(0, 0, false, false, false, false, true, 1, 1, 0, "A", "Editor")
	backspace.handleKeyDown(11, 0, false, false, false, false, true, 1, 1, 0, "B", "Editor")
	before := len(backspaceSink.keyboards)
	backspace.handleKeyDown(51, 0, true, false, false, false, false, 0, 5, 0, "删除", "Editor")
	backspace.handleKeyDown(51, 0, true, false, false, false, false, 0, 5, 0, "删除", "Editor")
	if len(backspaceSink.keyboards) != before {
		t.Fatalf("backspace autorepeat counted: before=%d after=%d", before, len(backspaceSink.keyboards))
	}
	if len(backspaceSink.words) != 2 || backspaceSink.words[0].counts.EnChars != -1 || backspaceSink.words[1].counts.EnChars != -1 {
		t.Fatalf("backspace correction not delivered: %+v", backspaceSink.words)
	}
	backspace.handleKeyDown(49, 0, false, false, false, false, false, 0, 4, 0, " ", "Editor")
	if got := backspaceSink.keyboards[len(backspaceSink.keyboards)-1].EnWords; got != 0 {
		t.Fatalf("deleted word settled as a word: %d", got)
	}
	if len(backspaceSink.shortcuts) != 0 {
		t.Fatalf("unexpected shortcuts: %+v", backspaceSink.shortcuts)
	}
}

const commandFlagValue = 1 << 20

func TestModifierAndMediaDoNotTriggerShortcutsOrSplitWords(t *testing.T) {
	sink := &recordingSink{}
	collector := New(sink)
	collector.handleKeyDown(0, 0, false, false, false, false, true, 1, 1, 0, "A", "Editor")
	collector.handleAuxKey(2, "修饰键", "Editor")
	collector.handleKeyDown(11, 0, false, false, false, false, true, 1, 1, 0, "B", "Editor")
	collector.handleAuxKey(3, "媒体键", "Editor")
	collector.handleKeyDown(49, 0, false, false, false, false, false, 0, 4, 0, " ", "Editor")
	if len(sink.keyboards) != 5 {
		t.Fatalf("physical keystrokes = %d, want 5: %+v", len(sink.keyboards), sink.keyboards)
	}
	if len(sink.shortcuts) != 0 {
		t.Fatalf("modifier/media triggered shortcut: %+v", sink.shortcuts)
	}
	if got := sink.keyboards[4].EnWords; got != 1 {
		t.Fatalf("modifier/media split the English word: %+v", sink.keyboards[4])
	}
	if sink.keyboards[1].Key != "修饰键" || sink.keyboards[3].Key != "媒体键" {
		t.Fatalf("aux key labels: %+v", sink.keyboards)
	}
}

func TestSecureInputEventIsDropped(t *testing.T) {
	sink := &recordingSink{}
	collector := New(sink)
	collector.handleKeyDown(0, 0, false, true, false, false, true, 1, 1, 0, "A", "Editor")
	if len(sink.keyboards) != 0 || len(sink.shortcuts) != 0 || len(sink.permissions) != 0 {
		t.Fatalf("secure event leaked: %+v", sink)
	}
}

func TestRimeChineseCommitZeroEnglishWordsAndResetWords(t *testing.T) {
	// With Chinese mode active, Rime composition keys never accumulate an
	// English word or emit English word counts.
	chineseSink := &recordingSink{}
	chinese := New(chineseSink)
	chinese.SetChineseMode(func() bool { return true })
	chinese.handleKeyDown(45, 0, false, false, true, true, true, 1, 1, 0, "N", "Editor")
	chinese.handleKeyDown(34, 0, false, false, true, true, true, 1, 1, 0, "I", "Editor")
	chinese.handleKeyDown(49, 0, false, false, true, true, false, 0, 4, 0, "空格", "Editor")
	for _, event := range chineseSink.keyboards {
		if event.EnChars != 0 || event.EnWords != 0 {
			t.Fatalf("Chinese Rime input counted English word: %+v", event)
		}
	}

	// If key events raced ahead of the ascii_mode update, ResetWords (called
	// on the Rime commit callback) clears the pending English word so the
	// following boundary cannot settle it.
	sink := &recordingSink{}
	collector := New(sink)
	collector.SetChineseMode(func() bool { return false })
	collector.handleKeyDown(45, 0, false, false, true, true, true, 1, 1, 0, "N", "Editor")
	collector.handleKeyDown(34, 0, false, false, true, true, true, 1, 1, 0, "I", "Editor")
	if len(sink.keyboards) != 2 || sink.keyboards[1].EnChars == 0 {
		t.Fatalf("fixture did not accumulate a pending English word: %+v", sink.keyboards)
	}
	if !collector.words.idleTimerActive() {
		t.Fatal("pending word did not arm idle timer")
	}
	collector.ResetWords()
	if collector.words.idleTimerActive() {
		t.Fatal("ResetWords left the idle timer armed")
	}
	if got := collector.words.Flush(); got.EnWords != 0 || got.EnChars != 0 {
		t.Fatalf("ResetWords left pending word counts: %+v", got)
	}
	collector.handleKeyDown(49, 0, false, false, false, false, false, 0, 4, 0, " ", "Editor")
	last := sink.keyboards[len(sink.keyboards)-1]
	if last.EnWords != 0 {
		t.Fatalf("Rime Chinese commit leaked English word: %+v", last)
	}
	if len(sink.words) != 0 {
		t.Fatalf("unexpected delayed English word after ResetWords: %+v", sink.words)
	}
}

func TestAuxKeysNeverClearPermissionAndStaleRimeActivityDetectsBrokenTap(t *testing.T) {
	sink := &recordingSink{}
	c := New(sink)
	if !c.PermissionRequired() {
		t.Fatal("new collector should start with PermissionRequired=true")
	}
	// Media and modifier keys must never clear a pending permission warning.
	c.handleAuxKey(3, "媒体键", "Editor")
	c.handleAuxKey(2, "修饰键", "Editor")
	if !c.PermissionRequired() {
		t.Fatal("handleAuxKey falsely cleared PermissionRequired")
	}

	// Simulate preflight clearing permission while tap silently drops keydowns.
	c.permission.Store(false)
	if c.PermissionRequired() || c.StalePermission() {
		t.Fatal("expected clear permission state before Rime activity")
	}
	c.MarkRimeActivity()
	if c.StalePermission() {
		t.Fatal("single Rime commit should not trigger stale permission yet")
	}
	c.MarkRimeActivity()
	if !c.StalePermission() || !c.PermissionRequired() {
		t.Fatalf("two live Rime commits with zero keydowns must trigger stale permission: stale=%v perm=%v", c.StalePermission(), c.PermissionRequired())
	}

	// A real keydown event proves Input Monitoring works and clears stale state.
	c.handleKeyDown(0, 0, false, false, false, false, true, 1, 1, 0, "A", "Editor")
	if c.StalePermission() || c.PermissionRequired() {
		t.Fatalf("real keydown did not clear permission state: stale=%v perm=%v", c.StalePermission(), c.PermissionRequired())
	}
	// Further Rime commits after keydown observed must never re-trigger stale state.
	c.MarkRimeActivity()
	c.MarkRimeActivity()
	if c.StalePermission() || c.PermissionRequired() {
		t.Fatal("Rime activity re-triggered stale permission after real keydown")
	}
}
