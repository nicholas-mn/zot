package modes

import (
	"context"
	"time"

	keymapcfg "github.com/patriceckhart/zot/packages/agent/keymap"
)

// compileConfiguredKeymap rebuilds the live keymap from cfg and returns any
// validation issues. Shared by startup and /reload so both read the same map.
func (i *Interactive) compileConfiguredKeymap() []string {
	bindings := keymapcfg.Commands(i.cfg.Keymap)
	for chord, binding := range i.cfg.KeyBindings {
		bindings[chord] = binding
	}
	compiled, issues := compileKeyBindings(bindings)
	i.keymap = compiled
	return issues
}

// runReload re-reads config.json and reloads every extension: the in-place
// equivalent of quitting and starting zot again, keeping the transcript,
// session and model. Extensions respawn on a goroutine because that takes a
// few hundred milliseconds.
func (i *Interactive) runReload(ctx context.Context) {
	var configErr error
	if i.cfg.ReloadSettings != nil {
		var saved ReloadedSettings
		saved, configErr = i.cfg.ReloadSettings()
		if configErr == nil {
			i.mu.Lock()
			i.cfg.Keymap = nil
			i.cfg.KeyBindings = saved.Keymap
			i.cfg.ExternalEditor = saved.ExternalEditor
			i.reloadErrors = append(i.reloadErrors, i.compileConfiguredKeymap()...)
			i.mu.Unlock()
			// Re-reads the theme file, so theme edits land too.
			i.applyThemeNow(saved.Theme)
		}
	}

	if i.cfg.Extensions == nil {
		msg, failed := "reloaded config.json", configErr != nil
		if configErr != nil {
			msg = "config.json: " + configErr.Error()
		}
		seq := i.setReloadStatus(msg, failed)
		i.invalidate()
		go i.dismissReloadStatus(ctx, seq, msg, failed)
		return
	}

	i.mu.Lock()
	i.statusOK = "reloading..."
	i.statusErr = ""
	i.mu.Unlock()
	i.invalidate()

	go func() {
		msg, failed := "", configErr != nil
		if configErr != nil {
			msg = "config.json: " + configErr.Error()
		}
		statsMsg, statsFailed := formatReloadStatus(i.cfg.Extensions.Reload(ctx, 2*time.Second))
		if msg != "" {
			msg += "; "
		}
		msg += statsMsg
		failed = failed || statsFailed
		seq := i.setReloadStatus(msg, failed)
		i.invalidate()
		go i.dismissReloadStatus(ctx, seq, msg, failed)
	}()
}
