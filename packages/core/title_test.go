package core

import (
	"context"
	"testing"

	"github.com/patriceckhart/zot/packages/provider"
)

type titleClient struct {
	reply string
	req   provider.Request
}

func (*titleClient) Name() string { return "test" }
func (c *titleClient) Stream(_ context.Context, req provider.Request) (<-chan provider.Event, error) {
	c.req = req
	ch := make(chan provider.Event, 2)
	ch <- provider.EventTextDelta{Delta: c.reply}
	ch <- provider.EventDone{}
	close(ch)
	return ch, nil
}

func TestShortTitleNormalizesReplyAndKeepsTranscript(t *testing.T) {
	client := &titleClient{reply: "\"Fix login bug.\"\nignored second line"}
	a := NewAgent(client, "test", "", nil)
	a.SetMessages([]provider.Message{{Role: provider.RoleUser, Content: []provider.Content{provider.TextBlock{Text: "work"}}}})
	before := a.Messages()

	title, err := a.ShortTitle(context.Background(), "please fix the login bug in the auth flow")
	if err != nil || title != "Fix login bug" {
		t.Fatalf("title = %q, err = %v", title, err)
	}
	if len(a.Messages()) != len(before) {
		t.Fatal("title request changed the transcript")
	}
	if client.req.System != shortTitleSystem || len(client.req.Messages) != 1 {
		t.Fatalf("request = %+v", client.req)
	}
}

func TestShortTitleNormalize(t *testing.T) {
	for reply, want := range map[string]string{
		"":                           "",
		"\n  Deploy staging now  \n": "Deploy staging now",
		"one two three four":         "one two three",
		"-- --":                      "",
	} {
		if got := normalizeShortTitle(reply); got != want {
			t.Errorf("normalize(%q) = %q, want %q", reply, got, want)
		}
	}
}
