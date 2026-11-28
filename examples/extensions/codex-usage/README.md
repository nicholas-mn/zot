# codex-usage — Codex allowance in zot

Shows the remaining ChatGPT/Codex subscription allowance and reset times.

Ported from the local pi extension `~/.pi/agent/extensions/codex-usage`,
itself an MIT-licensed adaptation of
[hknet/pi-usage-bars](https://github.com/hknet/pi-usage-bars); attribution
in [LICENSE](LICENSE).

## Build and install

```bash
cd examples/extensions/codex-usage
go build -o codex-usage .
zot ext install .
```

Restart zot or run `/reload-ext`.

## Use

- `/usage` — fetches fresh data, bypassing the shared cache, and shows it as
  a note. Example:
  `Codex 5h ████░░░░ 46% left ⟳ 45m · 7d ███████░ 82% left`
- `codex_usage` — a read-only tool the model can call. Same text; errors are
  returned as tool failures, never as zero or unlimited quota.

Percentages are the allowance **remaining**, not used. Bars are eight cells;
the countdown updates only when data is refreshed.

## Where the numbers come from

A single read-only GET to `https://chatgpt.com/backend-api/wham/usage` with the
Codex OAuth token stored by zot in `$ZOT_HOME/auth.json` (`openai.oauth`). A
custom provider base URL is never used for this request, and redirects are
refused, so the token only reaches that exact host.

Nothing is written to `auth.json`. Only the two quota windows (used percent,
window seconds, reset timestamp), the check time and a sanitized error are
cached, under this extension's data directory in `cache/` with `0600` files.
Response bodies, tokens and account identifiers are never logged or cached.

## Limits

- No footer/status bar (zot extensions have no persistent status area), and no
  automatic low-allowance warning in model context. Use `/usage` or the tool.
- The token is read, not refreshed. If it expired since the last Codex request,
  the check fails with `HTTP 401` until zot refreshes it on the next Codex turn
  or you run `/login` again.
- The cache is shared through a file but not locked across processes; two
  sessions can each fetch once per two minutes. Failures are cached for two
  minutes to avoid retry storms.
- The endpoint is undocumented and may change. Only the primary/secondary
  quota windows are shown, not paid credits or model-specific buckets.

## Test

```bash
go test ./examples/extensions/codex-usage/
```
