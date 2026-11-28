// codex-usage — shows the remaining ChatGPT/Codex subscription allowance.
//
// Ported from the local pi extension ~/.pi/agent/extensions/codex-usage,
// itself an MIT-licensed adaptation of hknet/pi-usage-bars; see LICENSE.
//
// Registers:
//
//	/usage        fetch fresh allowance, bypassing the shared cache
//	codex_usage   read-only tool for the model
//
// Reads the Codex OAuth token from $ZOT_HOME/auth.json (openai.oauth).
// Never writes credentials; only the quota windows are cached, under the
// extension's own data directory.
//
// Build:
//
//	cd examples/extensions/codex-usage
//	go build -o codex-usage .
//
// Install:
//
//	zot ext install .
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/patriceckhart/zot/packages/agent/ext"
)

const (
	endpoint = "https://chatgpt.com/backend-api/wham/usage"
	cacheTTL = 2 * time.Minute
)

var (
	usageURL = endpoint
	client   = &http.Client{
		Timeout: 15 * time.Second,
		// Never follow redirects: the bearer token goes to this exact URL only.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	timeNow = time.Now
	cacheMu sync.Mutex

	errNoWindows     = errors.New("No quota windows returned")
	errInvalidWindow = errors.New("Invalid quota window")
	errLogin         = errors.New("Codex login required (/login)")
	errNetwork       = errors.New("Network error or unexpected response")
)

type statusError struct{ Code int }

func (e statusError) Error() string { return fmt.Sprintf("HTTP %d", e.Code) }

type rateWindow struct {
	UsedPercent        *float64 `json:"used_percent"`
	LimitWindowSeconds *float64 `json:"limit_window_seconds"`
	ResetAt            *float64 `json:"reset_at,omitempty"`
}

type usageData struct {
	RateLimit struct {
		PrimaryWindow   *rateWindow `json:"primary_window"`
		SecondaryWindow *rateWindow `json:"secondary_window"`
	} `json:"rate_limit"`
}

// windows returns the quota windows, rejecting malformed payloads so a bad
// response is reported as unavailable rather than as zero or unlimited quota.
func (d *usageData) windows() ([]rateWindow, error) {
	if d == nil {
		return nil, errNoWindows
	}
	var out []rateWindow
	for _, w := range []*rateWindow{d.RateLimit.PrimaryWindow, d.RateLimit.SecondaryWindow} {
		if w == nil {
			continue
		}
		if w.UsedPercent == nil || w.LimitWindowSeconds == nil ||
			math.IsNaN(*w.UsedPercent) || math.IsInf(*w.UsedPercent, 0) ||
			*w.UsedPercent < 0 || *w.UsedPercent > 100 ||
			math.IsNaN(*w.LimitWindowSeconds) || math.IsInf(*w.LimitWindowSeconds, 0) ||
			*w.LimitWindowSeconds <= 0 {
			return nil, errInvalidWindow
		}
		out = append(out, *w)
	}
	if len(out) == 0 {
		return nil, errNoWindows
	}
	return out, nil
}

func formatUsage(d *usageData, now time.Time) (string, error) {
	windows, err := d.windows()
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(windows))
	for _, w := range windows {
		remaining := 100 - *w.UsedPercent
		hours := *w.LimitWindowSeconds / 3600
		label := strconv.FormatFloat(hours, 'f', -1, 64) + "h"
		if hours >= 24 {
			label = fmt.Sprintf("%dd", int(math.Round(hours/24)))
		}
		filled := int(math.Round(remaining / 100 * 8))
		part := fmt.Sprintf("%s %s%s %s%% left", label,
			strings.Repeat("█", filled), strings.Repeat("░", 8-filled),
			strconv.FormatFloat(remaining, 'f', -1, 64))
		if w.ResetAt != nil && *w.ResetAt > 0 &&
			!math.IsNaN(*w.ResetAt) && !math.IsInf(*w.ResetAt, 0) {
			minutes := int(math.Ceil((*w.ResetAt*1000 - float64(now.UnixMilli())) / 60000))
			part += " ⟳ " + formatMinutes(max(0, minutes))
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, " · "), nil
}

func formatMinutes(m int) string {
	switch {
	case m >= 1440:
		return fmt.Sprintf("%dd %dh", m/1440, m%1440/60)
	case m >= 60:
		return fmt.Sprintf("%dh %dm", m/60, m%60)
	default:
		return fmt.Sprintf("%dm", m)
	}
}

type snapshot struct {
	CheckedAt int64      `json:"checked_at"`
	Data      *usageData `json:"data,omitempty"`
	Error     string     `json:"error,omitempty"`
}

func (s snapshot) fresh(now time.Time) bool {
	age := now.UnixMilli() - s.CheckedAt
	if s.CheckedAt <= 0 || age < 0 || age >= cacheTTL.Milliseconds() {
		return false
	}
	if s.Error != "" {
		return knownError(s.Error)
	}
	windows, err := s.Data.windows()
	if err != nil {
		return false
	}
	for _, w := range windows {
		if w.ResetAt != nil && *w.ResetAt > 0 {
			reset := *w.ResetAt * 1000
			// A window that reset after the snapshot makes it stale.
			if reset > float64(s.CheckedAt) && reset <= float64(now.UnixMilli()) {
				return false
			}
		}
	}
	return true
}

// knownError accepts only diagnostics this extension writes, so a corrupt or
// hand-edited cache cannot put arbitrary text in front of the model.
func knownError(msg string) bool {
	if msg == errNetwork.Error() || msg == errNoWindows.Error() || msg == errInvalidWindow.Error() {
		return true
	}
	_, err := strconv.Atoi(strings.TrimPrefix(msg, "HTTP "))
	return strings.HasPrefix(msg, "HTTP ") && err == nil
}

func (s snapshot) text() (string, error) {
	if s.Error != "" {
		return "", errors.New(s.Error)
	}
	formatted, err := formatUsage(s.Data, timeNow())
	if err != nil {
		return "", err
	}
	return "Codex " + formatted, nil
}

type tokenInfo struct {
	AccessToken string
	AccountID   string
}

type oauthCreds struct {
	AccessToken string `json:"access_token"`
	AccountID   string `json:"account_id"`
}

type authFile struct {
	OpenAI struct {
		OAuth *oauthCreds `json:"oauth"`
	} `json:"openai"`
	Additional map[string]struct {
		OAuth *oauthCreds `json:"oauth"`
	} `json:"additional_api_key_creds"`
}

// stateDir returns zot's state directory. Newer hosts send it in hello_ack;
// older ones need the same resolution zot uses for itself.
func stateDir(h ext.HostInfo) string {
	if h.StateDir != "" {
		return h.StateDir
	}
	if v := os.Getenv("ZOT_HOME"); v != "" {
		return v
	}
	if v := os.Getenv("XDG_STATE_HOME"); v != "" {
		return filepath.Join(v, "zot")
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "zot")
	case "windows":
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "zot")
	}
	return filepath.Join(home, ".local", "state", "zot")
}

// loadToken reads zot's stored Codex OAuth credential. It never refreshes or
// writes it: zot refreshes on the next Codex request, so an expired token
// surfaces as HTTP 401 until then.
func loadToken(stateDir string) (tokenInfo, error) {
	if stateDir == "" {
		return tokenInfo{}, errLogin
	}
	b, err := os.ReadFile(filepath.Join(stateDir, "auth.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return tokenInfo{}, errLogin
		}
		return tokenInfo{}, err
	}
	var creds authFile
	if err := json.Unmarshal(b, &creds); err != nil {
		return tokenInfo{}, err
	}
	oauth := creds.OpenAI.OAuth
	if oauth == nil {
		oauth = creds.Additional["openai-codex"].OAuth
	}
	if oauth == nil || oauth.AccessToken == "" {
		return tokenInfo{}, errLogin
	}
	return tokenInfo{AccessToken: oauth.AccessToken, AccountID: oauth.AccountID}, nil
}

func cacheKey(t tokenInfo) string {
	identity := "token:" + t.AccessToken
	if t.AccountID != "" {
		identity = "account:" + t.AccountID
	}
	sum := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(sum[:])
}

func fetchUsage(token string) (*usageData, error) {
	req, err := http.NewRequest(http.MethodGet, usageURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, statusError{resp.StatusCode}
	}
	var data usageData
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data); err != nil {
		return nil, err
	}
	if _, err := data.windows(); err != nil {
		return nil, err
	}
	return &data, nil
}

// sanitized keeps known-safe messages and hides response bodies and auth
// errors, which can contain private data.
func sanitized(err error) string {
	var status statusError
	switch {
	case errors.As(err, &status):
		return status.Error()
	case errors.Is(err, errNoWindows), errors.Is(err, errInvalidWindow):
		return err.Error()
	default:
		return errNetwork.Error()
	}
}

func fetchSnapshot(token string) snapshot {
	data, err := fetchUsage(token)
	checkedAt := timeNow().UnixMilli()
	if err != nil {
		return snapshot{CheckedAt: checkedAt, Error: sanitized(err)}
	}
	return snapshot{CheckedAt: checkedAt, Data: data}
}

func readSnapshot(path string, now time.Time) (snapshot, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return snapshot{}, false
	}
	var s snapshot
	if json.Unmarshal(b, &s) != nil || !s.fresh(now) {
		return snapshot{}, false
	}
	return s, true
}

func writeSnapshot(path string, s snapshot) {
	b, err := json.Marshal(s)
	if err != nil {
		return
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".codex-usage-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err == nil {
		_, err = tmp.Write(b)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		_ = os.Rename(tmp.Name(), path)
	}
}

// usageText returns the formatted allowance. Snapshots are shared through
// <data>/cache for cacheTTL. force ignores a fresh snapshot but still adopts
// one written after this call started.
//
// shortcut: no cross-process lock, so two zot sessions can each fetch once per
// cacheTTL; add a lock file if the endpoint starts rate-limiting.
func usageText(dataDir, stateDir string, force bool) (string, error) {
	tok, err := loadToken(stateDir)
	if err != nil {
		return "", err
	}
	if dataDir == "" {
		dataDir = stateDir
	}
	path := filepath.Join(dataDir, "cache", cacheKey(tok)+".json")
	started := timeNow()

	cacheMu.Lock()
	defer cacheMu.Unlock()

	if snap, ok := readSnapshot(path, started); ok && (!force || snap.CheckedAt > started.UnixMilli()) {
		return snap.text()
	}
	snap := fetchSnapshot(tok.AccessToken)
	writeSnapshot(path, snap)
	return snap.text()
}

func main() {
	e := ext.New("codex-usage", "1.0.0")

	e.Command("usage", "show current Codex allowance and reset times", func(string) ext.Response {
		h := e.Host()
		text, err := usageText(h.DataDir, stateDir(h), true)
		if err != nil {
			return ext.Errorf("Codex usage unavailable: %v", err)
		}
		return ext.Display(text)
	})

	e.Tool("codex_usage",
		"Check current Codex subscription allowance remaining and reset times. Read-only; percentages are remaining quota, not tokens or an exact number of requests. Call only for an explicit usage request or to verify allowance after waiting; do not poll during jobs.",
		json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		func(json.RawMessage) ext.ToolResult {
			h := e.Host()
			text, err := usageText(h.DataDir, stateDir(h), false)
			if err != nil {
				return ext.TextErrorResult("Codex usage unavailable: " + err.Error())
			}
			return ext.TextResult(text)
		})

	if err := e.Run(); err != nil {
		e.Logf("fatal: %v", err)
	}
}
