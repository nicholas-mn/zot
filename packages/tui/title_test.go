package tui

import (
	"strings"
	"testing"
)

func TestReportTitle(t *testing.T) {
	if got := ReportTitle("  "); got != "" {
		t.Fatalf("empty title = %q, want empty", got)
	}
	if got, want := ReportTitle("Fix login"), "\x1b]2;Fix login\x07"; got != want {
		t.Fatalf("title = %q, want %q", got, want)
	}
	if got, want := ReportTitle("Fix\x1b]2;evil\x07 login"), "\x1b]2;Fix ]2;evil  login\x07"; got != want {
		t.Fatalf("control characters = %q, want %q", got, want)
	}
	if got := ReportTitle(strings.Repeat("x", 200)); got != "\x1b]2;"+strings.Repeat("x", 80)+"\x07" {
		t.Fatalf("long title = %q", got)
	}
}
