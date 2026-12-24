# wl bug and security review — 2026-12-24

Scope: whole repo at `314f82d` (2.8k lines Go) plus how it drives `yf-go`
(`v0.0.0-20251025053802-3c074de3afe9`). Every finding below was checked
against the code; most were reproduced with a test, a live Yahoo call or the
race detector. Tools: `go vet`, `staticcheck` (clean), `govulncheck`,
`go test -race`.

## Fixed in this repo (one commit each, with tests)

| # | Commit | Finding |
|---|--------|---------|
| 1 | `720e588` | Table output hid quote-fetch failures: a typo'd symbol, Yahoo outage or no network rendered blank rows with no message and exit 0. Failed symbols are now reported once on stderr (`wl: SYM: message`). |
| 2 | `50dda74` | Terminal escape injection: YAML text and Yahoo strings went to the terminal raw, so ESC/OSC in a note or company field could clear the screen or set the window title. `render.TermSafe` replaces control characters in cells, headers, list titles and `--list`. |
| 3 | `8dadfe7` | `ccy` column was always blank: `summaryDetail.currency` is a plain string, not `{raw,fmt}`. |
| 4 | `99e8ea1` | `ceo` column picked the wrong person: substring "president" matched "Senior Vice President of Retail" (AAPL showed Deirdre O'Brien), and the first hit beat a later CEO. Whole-word ranking CEO > president > representative director. |
| 5 | `457043e` | `--sort` comparator was not transitive when a column mixed numbers and text (`2 < 10 < "1x" < 2`), and "up 12%" / "Sony 2025" parsed as numbers; the `.fmt→.raw` swap only covered the first fallback path. |
| 6 | `c93210b` | `--no-color` still emitted ANSI (StyleColoredDark backgrounds, bold titles). |
| 7 | `136fd11` | Config column sets with capitals (`myVal`) were unusable and overriding `assetProfile` added a duplicate — viper lower-cases keys. Set names are now case-insensitive. |
| 8 | `5374854` | A mistyped `--config` was silently ignored; README's "config dir becomes WL home" was not implemented. |
| 9 | `736e30e` | An entry without `sym` (typically a misspelled `watchlist:` key) rendered a blank row and dropped the group's symbols; now a load error naming the group and keys. |
| 10 | `6410ead` | `--db-dsn` (may carry a password) was echoed in the not-implemented error; `--cache-ttl` help contradicted the code. |
| 11 | `9c3d976` | Long cells wrapped mid-word ("Represe/ntative"). |
| 12 | `4d2d730` | `golang.org/x/text` v0.22.0 and `x/sys` v0.30.0 carried known vulns (imported, not called); bumped, go directive 1.26. |
| 13 | `1b6a051` | Dead code removed (unused Quote/Fundamentals types, `filter.Exact`, `DBSource`). |

An independent review of these commits found three regressions, fixed in
`ffcc636` (qualified "Group/Deputy CEO" titles outranked the president) and
`f6f3cc3` (soft wrap merged multi-line notes; `15x`, `1,850円`, `￥1,850`,
`1.2bn` stopped parsing as numbers; CR of CRLF shown as U+FFFD).

## Open, ranked (not fixed here)

1. **Data race in yf-go's Client under wl's 8-way fetch — other repo.**
   `yf-go/quotesummary_v10.go:28` reads `c.crumb` while `:55` / `:136` write it,
   with no lock; `client.go:203,211-212` and `client_store.go:78,90` do the same
   for `sessionWarmed`/state. wl calls `QuoteSummary` from 8 goroutines on one
   client (`pkg/wl/pipeline/pipeline.go:79-96`). `go test -race` with a fake
   transport reports `WARNING: DATA RACE`.
   Failure: cold start (no `~/.yf/state.json`) or a 401/"invalid crumb" mid-run →
   several goroutines fetch crumbs at once and clear each other's crumb; a
   goroutine can send a request with an empty or torn crumb and fail; concurrent
   `saveState` writes share `state.json.tmp` (`client_store.go:142`), as do two
   writers of one cache key (`cache_file.go:76`, a symbol in two lists — 10 such
   in the live lists).
   Fix: in yf-go, guard crumb/session/jar state with a mutex and single-flight
   `ensureCrumb`; write temp files with `os.CreateTemp`. Then bump yf-go here.
   ~30 min in yf-go.
2. **Rebuild with Go ≥ 1.26.12.** The installed `~/bin/wl` was built with
   go1.25.0; with go1.26.10 govulncheck still reports reachable `net/http`
   CVEs (GO-2026-7049/7051/7052, 6859). `go1.26.12` reports none. Low impact for
   a CLI that only calls Yahoo. Fix: build with `GOTOOLCHAIN=go1.26.12` (done
   for the binary built today) and install that toolchain under `~/opt/go`.
3. **Glob filter cannot cross `/`** — `pkg/wl/filter/filter.go:66` uses
   `filepath.Match`, so `-f 'Jap*'` matches nothing for `Japan/activists`
   (verified; exit 0, empty output). README only shows `watchlist/*`.
   Fix: match globs with `*` spanning `/` (or document that it doesn't); the
   default substring filter already covers most uses.
4. **Unnamed nested groups duplicate list names** —
   `pkg/wl/source/yaml.go:180` keeps the parent path for a group without
   `name`, so its items become a second list with the same name (verified:
   two `CORE` tables). Fix: require `name` on nested groups, or merge their
   items into the parent list.
5. **Same symbol fetched once per list** — `pipeline.go:86-96` fetches per
   (list, item); the live lists repeat 10 symbols. Fix: fetch each
   (symbol, module set) once and share the result. Efficiency only.
6. **`mktcap`/price sorts mix currencies** — sorting `7203.T` (JPY) and `AAPL`
   (USD) by `mktcap` compares ¥42T with $5T. Fix: sort on a USD-converted
   value or warn when a sorted Yahoo column spans currencies.
7. **Name precedence differs by format** — table prefers the YAML `name`
   (`pkg/wl/render/table.go:372`), JSON prefers Yahoo's (`json.go:57`).
   Documented, but surprising. Pick one rule.
8. **Colour is on when stdout is not a TTY and `NO_COLOR` is ignored**
   (`cmd/wl/main.go:538`). Fix: default `Color` to `isatty(stdout) && NO_COLOR==""`.
9. **Directory walk descends into hidden directories** (`yaml.go:33`), so a
   `.git` or editor backup dir with `*.yaml` would load as watchlists. Fix: skip
   dot-dirs.
10. **Leftover reserved flags** — `--source db` / `--db-dsn` only return
    "not implemented" (`main.go:356,550`); `Wl_HOME` env alias
    (`main.go:68`). Recommend removing both.

## Deploy

`~/bin/wl` symlinks to the repo's `wl` binary (git-ignored); rebuilt with
`GOTOOLCHAIN=go1.26.12 make build`. No other program calls the binary.
