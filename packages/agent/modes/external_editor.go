package modes

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// errInputPaused is returned by the pausable key source while an external
// editor owns the terminal. The reader loop treats it as "no key yet".
var errInputPaused = errors.New("input paused")

// externalEditorCommand resolves the command launched by Ctrl+G. The
// configured value wins, then VISUAL/EDITOR, then a platform default.
func externalEditorCommand(configured string) string {
	if configured = strings.TrimSpace(configured); configured != "" {
		return configured
	}
	if visual := strings.TrimSpace(os.Getenv("VISUAL")); visual != "" {
		return visual
	}
	if editor := strings.TrimSpace(os.Getenv("EDITOR")); editor != "" {
		return editor
	}
	if runtime.GOOS == "windows" {
		return "notepad"
	}
	return "nano"
}

// editInExternalEditor writes content to a temp file, runs the editor on
// it, and returns the saved text. A launch failure or non-zero exit leaves
// the prompt untouched. Command arguments are split on whitespace, matching
// the usual "code --wait" style value.
func editInExternalEditor(command, content string) (string, error) {
	dir, err := os.MkdirTemp("", "zot-editor-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	path := filepath.Join(dir, "prompt.md")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", err
	}

	fields := strings.Fields(command)
	if len(fields) == 0 {
		return "", errors.New("external editor command is empty")
	}
	cmd := exec.Command(fields[0], append(fields[1:], path)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}

	edited, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimPrefix(string(edited), "\ufeff"), "\n"), nil
}
