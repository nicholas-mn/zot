package modes

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/patriceckhart/zot/packages/tui"
)

func TestExternalEditorCommandPrecedence(t *testing.T) {
	t.Setenv("VISUAL", "vis")
	t.Setenv("EDITOR", "ed")
	if got := externalEditorCommand(" configured "); got != "configured" {
		t.Fatalf("configured command = %q", got)
	}
	if got := externalEditorCommand(""); got != "vis" {
		t.Fatalf("VISUAL command = %q", got)
	}
	t.Setenv("VISUAL", "")
	if got := externalEditorCommand(""); got != "ed" {
		t.Fatalf("EDITOR command = %q", got)
	}
	t.Setenv("EDITOR", "")
	want := "nano"
	if runtime.GOOS == "windows" {
		want = "notepad"
	}
	if got := externalEditorCommand(""); got != want {
		t.Fatalf("default command = %q, want %q", got, want)
	}
}

func TestEditInExternalEditorRoundTrip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script editor")
	}
	script := filepath.Join(t.TempDir(), "editor.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf 'edited\\n' > \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := editInExternalEditor(script, "original")
	if err != nil {
		t.Fatal(err)
	}
	if got != "edited" {
		t.Fatalf("content = %q, want %q", got, "edited")
	}
}

func TestEditInExternalEditorFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script editor")
	}
	script := filepath.Join(t.TempDir(), "editor.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := editInExternalEditor(script, "original"); err == nil {
		t.Fatal("expected an error for a non-zero editor exit")
	}
}

func TestCtrlGOpensExternalEditor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script editor")
	}
	script := filepath.Join(t.TempDir(), "editor.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf 'edited\\n' > \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	i := NewInteractive(InteractiveConfig{Terminal: &cleanupTestTerminal{}, ExternalEditor: script})
	i.ed.SetValue("original")
	i.handleKey(context.Background(), tui.Key{Kind: tui.KeyRune, Rune: 'g', Ctrl: true})
	if got := i.ed.Value(); got != "edited" {
		t.Fatalf("editor value = %q, want %q", got, "edited")
	}
}
