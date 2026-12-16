package collector

import "strings"

// KeyEvent is the privacy-safe portion of a keyboard event. It never carries typed text.
type KeyEvent struct {
	Key          string
	App          string
	Printable    bool
	IME          bool
	Secure       bool
	Cmd          bool
	Ctrl         bool
	Alt          bool
	Shift        bool
	UnicodeCount int
	Estimated    int
}

type ShortcutEvent struct {
	Key            string
	Cmd, Ctrl, Alt bool
	Shift          bool
	App            string
	Secure         bool
}

type EventSink interface {
	Keyboard(KeyEvent)
	Shortcut(ShortcutEvent)
	PermissionRequired(bool)
}

// Estimate returns the exact ASCII estimate outside an input method.
func Estimate(event KeyEvent) int {
	if event.Secure || event.IME || event.Cmd || event.Ctrl || event.Alt {
		return 0
	}
	if event.Printable {
		return 1
	}
	return 0
}

// EstimateIMECommit counts a committed IME burst without persisting its contents.
func EstimateIMECommit(text string) int {
	count := 0
	for _, r := range text {
		if r != ' ' && r != '\t' && r != '\n' && r != '\r' {
			count++
		}
	}
	return count
}

// NormalizeShortcut emits the compact native modifier notation.
func NormalizeShortcut(event ShortcutEvent) string {
	parts := make([]string, 0, 5)
	if event.Cmd {
		parts = append(parts, "⌘")
	}
	if event.Ctrl {
		parts = append(parts, "⌃")
	}
	if event.Alt {
		parts = append(parts, "⌥")
	}
	if event.Shift {
		parts = append(parts, "⇧")
	}
	key := event.Key
	if key == " " || key == "空格" {
		key = "空格"
	} else {
		key = strings.ToUpper(strings.TrimSpace(key))
	}
	return strings.Join(parts, "") + key
}

func IsShortcut(event ShortcutEvent) bool {
	return event.Cmd || event.Ctrl || event.Alt
}
