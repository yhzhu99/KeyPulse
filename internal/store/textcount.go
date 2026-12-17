package store

import "unicode"

type TextCounts struct {
	ZhChars int
	EnWords int
	EnChars int
}

func isCJK(r rune) bool {
	return (r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0x20000 && r <= 0x2FA1F)
}

func isASCIIWordRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9') || r == '\'' || r == '-'
}

func isASCIILetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func CountText(text string) TextCounts {
	var result TextCounts
	word := make([]rune, 0, 16)
	flush := func() {
		if len(word) == 0 {
			return
		}
		hasLetter := false
		for _, r := range word {
			if isASCIILetter(r) {
				hasLetter = true
			}
		}
		if hasLetter {
			result.EnWords++
		}
		word = word[:0]
	}
	for _, r := range text {
		switch {
		case isCJK(r):
			flush()
			result.ZhChars++
		case isASCIIWordRune(r):
			word = append(word, r)
		default:
			flush()
			if !unicode.IsSpace(r) {
				// Non-CJK, non-ASCII punctuation is a boundary only.
			}
		}
		if isASCIILetter(r) || (r >= '0' && r <= '9') {
			result.EnChars++
		}
	}
	flush()
	return result
}
