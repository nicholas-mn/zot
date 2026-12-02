package modes

import (
	"context"
	"time"

	"github.com/patriceckhart/zot/packages/core"
	"github.com/patriceckhart/zot/packages/tui"
)

const tabTitleTimeout = 30 * time.Second

// maybeTabTitleLocked starts a side request that names the first prompt of a
// fresh session. Caller holds i.mu. Resumed sessions already have messages and
// keep their existing title.
func (i *Interactive) maybeTabTitleLocked(text string) {
	if text == "" || !tui.InHerdrPane() {
		return
	}
	agent := i.agent
	if agent == nil || agent.Client == nil || i.cfg.Terminal == nil || len(agent.Messages()) > 0 {
		return
	}
	go i.setTabTitle(agent, text)
}

func (i *Interactive) setTabTitle(agent *core.Agent, prompt string) {
	ctx := i.runCtx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, tabTitleTimeout)
	defer cancel()

	title, err := agent.ShortTitle(ctx, prompt)
	if err != nil || title == "" {
		return // no title is better than interrupting the run
	}
	seq := tui.ReportTitle(title)
	if seq == "" {
		return
	}
	i.mu.Lock()
	if !i.suspended && i.agent == agent {
		_, _ = i.cfg.Terminal.Write([]byte(seq))
	}
	i.mu.Unlock()
	i.invalidate()
}
