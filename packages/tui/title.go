package tui

import (
	"strings"
	"unicode"
)

// ReportTitle returns the OSC 2 sequence that sets the terminal window or
// tab title. Control characters are replaced so a model-authored title cannot
// inject terminal escapes, and an empty title returns "" so callers can write
// it unconditionally.
func ReportTitle(title string) string {
	title = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, title)
	if runes := []rune(title); len(runes) > 80 {
		title = string(runes[:80])
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return ""
	}
	return "\x1b]2;" + title + "\x07"
}
