package core

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/patriceckhart/zot/packages/provider"
)

const shortTitleSystem = "Name the task in the user's message as a terminal tab title: 2 words, 3 only when needed. " +
	"Always English, even when the message is not. Reply with the title only, without quotes or punctuation."

// ShortTitle asks the active model for a two- or three-word task name. It is a
// side request: it never appends to the transcript or changes the session.
func (a *Agent) ShortTitle(ctx context.Context, prompt string) (string, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", fmt.Errorf("no prompt to name")
	}
	if a.Client == nil {
		return "", fmt.Errorf("no provider for title")
	}
	if runes := []rune(prompt); len(runes) > 4000 {
		prompt = string(runes[:4000])
	}
	reply, err := a.streamSummary(ctx, "title", provider.Request{
		Model:     a.Model,
		System:    shortTitleSystem,
		MaxTokens: 2048,
		Messages: []provider.Message{{
			Role:    provider.RoleUser,
			Content: []provider.Content{provider.TextBlock{Text: prompt}},
			Time:    time.Now(),
		}},
	}, nil)
	if err != nil {
		return "", err
	}
	return normalizeShortTitle(reply), nil
}

// normalizeShortTitle keeps the first line and at most three word tokens so
// punctuation, quotes, or a chatty reply cannot widen the tab title.
func normalizeShortTitle(reply string) string {
	line := ""
	for _, candidate := range strings.Split(reply, "\n") {
		if line = strings.TrimSpace(candidate); line != "" {
			break
		}
	}
	words := strings.FieldsFunc(line, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if len(words) > 3 {
		words = words[:3]
	}
	return strings.Join(words, " ")
}
