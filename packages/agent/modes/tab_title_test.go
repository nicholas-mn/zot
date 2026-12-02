package modes

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/patriceckhart/zot/packages/core"
	"github.com/patriceckhart/zot/packages/provider"
	"github.com/patriceckhart/zot/packages/tui"
)

type tabTitleTerminal struct {
	mu  sync.Mutex
	out strings.Builder
}

func (t *tabTitleTerminal) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.out.Write(b)
}
func (t *tabTitleTerminal) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.out.String()
}
func (*tabTitleTerminal) Size() (int, int)        { return 80, 24 }
func (*tabTitleTerminal) OnResize(func())         {}
func (*tabTitleTerminal) SetNonblock(bool) error  { return nil }
func (*tabTitleTerminal) ReadByte() (byte, error) { return 0, io.EOF }
func (*tabTitleTerminal) EnterRaw() (func() error, error) {
	return func() error { return nil }, nil
}
func (*tabTitleTerminal) PeekByteTimeout(time.Duration) (byte, bool, error) {
	return 0, false, io.EOF
}

type tabTitleClient struct{ reply string }

func (*tabTitleClient) Name() string { return "test" }
func (c *tabTitleClient) Stream(context.Context, provider.Request) (<-chan provider.Event, error) {
	ch := make(chan provider.Event, 2)
	ch <- provider.EventTextDelta{Delta: c.reply}
	ch <- provider.EventDone{}
	close(ch)
	return ch, nil
}

func TestFirstPromptSetsHerdrTabTitle(t *testing.T) {
	t.Setenv("HC_TERMINAL_ID", "t1")
	term := &tabTitleTerminal{}
	agent := core.NewAgent(&tabTitleClient{reply: "\"Fix login bug.\""}, "test", "", nil)
	i := NewInteractive(InteractiveConfig{Terminal: term, Agent: agent})

	i.mu.Lock()
	i.maybeTabTitleLocked("please fix the login bug")
	i.mu.Unlock()

	want := tui.ReportTitle("Fix login bug")
	deadline := time.Now().Add(2 * time.Second)
	for term.String() != want && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := term.String(); got != want {
		t.Fatalf("terminal title = %q, want %q", got, want)
	}
}
