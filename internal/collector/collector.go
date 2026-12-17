package collector

import "strings"

type KeyEvent struct {
	Key, App                                                    string
	Printable, IME, SquirrelRime, Secure, Cmd, Ctrl, Alt, Shift bool
	UnicodeCount                                                int
	ZhChars, EnWords, EnChars                                   int
}
type ShortcutEvent struct {
	Key                   string
	Cmd, Ctrl, Alt, Shift bool
	App                   string
	Secure                bool
}
type EventSink interface {
	Keyboard(KeyEvent)
	Shortcut(ShortcutEvent)
	PermissionRequired(bool)
}

type WordSink interface {
	WordCounts(app string, counts WordCounts)
}

func NormalizeShortcut(event ShortcutEvent) string {
	p := []string{}
	if event.Cmd {
		p = append(p, "⌘")
	}
	if event.Ctrl {
		p = append(p, "⌃")
	}
	if event.Alt {
		p = append(p, "⌥")
	}
	if event.Shift {
		p = append(p, "⇧")
	}
	k := event.Key
	if k == " " || k == "空格" {
		k = "空格"
	} else {
		k = strings.ToUpper(strings.TrimSpace(k))
	}
	return strings.Join(p, "") + k
}
func IsShortcut(event ShortcutEvent) bool { return event.Cmd || event.Ctrl || event.Alt }
