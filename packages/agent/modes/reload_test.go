package modes

import (
	"context"
	"errors"
	"strings"
	"testing"

	keymapcfg "github.com/patriceckhart/zot/packages/agent/keymap"
	"github.com/patriceckhart/zot/packages/tui"
)

func newReloadTestInteractive(settings func() (ReloadedSettings, error)) *Interactive {
	return NewInteractive(InteractiveConfig{Theme: tui.Dark, Terminal: &cleanupTestTerminal{}, ReloadSettings: settings})
}

func TestRunReloadAppliesConfigKeymap(t *testing.T) {
	i := newReloadTestInteractive(func() (ReloadedSettings, error) {
		return ReloadedSettings{Keymap: keymapcfg.Commands(map[string]string{"ctrl+g": "/help"})}, nil
	})
	i.runReload(context.Background())

	if cmd := lookupKeymap(i.keymap, tui.Key{Kind: tui.KeyRune, Rune: 'g', Ctrl: true}); cmd != "/help" {
		t.Fatalf("keymap after reload = %q, want /help", cmd)
	}
}

func TestReloadIsCataloguedBuiltin(t *testing.T) {
	if !isKnownSlashCommand("/reload") {
		t.Fatal("/reload is not a known slash command")
	}
	if !slashCancelsTurn("/RELOAD") {
		t.Fatal("/reload must cancel the active turn first")
	}
}

func TestRunReloadReportsConfigError(t *testing.T) {
	i := newReloadTestInteractive(func() (ReloadedSettings, error) {
		return ReloadedSettings{}, errors.New("parse config: bad")
	})
	i.runReload(context.Background())

	i.mu.Lock()
	defer i.mu.Unlock()
	if !strings.Contains(i.statusErr, "config.json: parse config: bad") {
		t.Fatalf("status error = %q, want config error", i.statusErr)
	}
	if i.cfg.KeyBindings != nil {
		t.Fatalf("keymap changed despite config error: %v", i.cfg.KeyBindings)
	}
}
