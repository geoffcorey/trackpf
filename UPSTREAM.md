# Upstream: achannarasappa/ticker

`internal/ticker/` is a port of [ticker](https://github.com/achannarasappa/ticker)
(GPL-3.0), which is why trackpf is also licensed GPL-3.0 (see `LICENSE`).

| | |
|---|---|
| Upstream commit | `3e659aad55959e56123a83144295917a2f4dadc5` (2026-06-28) |
| Ported on | 2026-11-29 |

## Path mapping

| Upstream | trackpf |
|---|---|
| `internal/common` | `internal/ticker/common` |
| `internal/asset` | `internal/ticker/asset` |
| `internal/monitor/**` | `internal/ticker/monitor/**` |
| `internal/sorter` | `internal/ticker/sorter` |
| `internal/cache` | `internal/ticker/cache` (used only by upstream tests; the app uses `internal/market.Cache` on SQLite) |
| `test/websocket` | `internal/ticker/testutil/websocket` |
| `internal/cli/cli.go` `getSymbolAndSource` | re-implemented in `internal/market/symbol.go` (no `.X` CSV lookup) |
| `cmd`, `internal/cli`, `internal/ui`, `internal/print`, `internal/updater` | not ported (TUI/CLI) |

The only mechanical change is the import path rewrite:

```sh
sed -i -e 's#github.com/achannarasappa/ticker/v5/internal/#trackpf/internal/ticker/#g' \
       -e 's#github.com/achannarasappa/ticker/v5/test/websocket#trackpf/internal/ticker/testutil/websocket#g'
```

## Local modifications

Every intentional change is marked with a `// trackpf:` comment (`grep -rn "trackpf:" internal/ticker`).

1. `asset/asset.go` `getLots`: include `FixedCost` for every lot of a symbol, not
   just the first. Regression test added in `asset/asset_test.go`. Worth sending upstream.
2. `monitor/yahoo/unary/unary.go` `getQuotes`: retry at most once after a session
   refresh. Upstream recursed without limit while Yahoo kept answering 4xx (e.g. 429),
   hanging the caller. Regression test added in `unary_test.go`. Worth sending upstream.
3. HTTP client timeouts (15s) in `monitor/yahoo/unary` (`NewUnaryAPI`,
   `createClientWithRedirectLimit`) and `monitor/coinbase/unary` (`NewUnaryAPI`).
   Upstream clients had no timeout, so a stalled connection hung the poller.
4. `monitor/coinbase/monitor-price/streamer/streamer.go` `transformPriceTick`: change
   percent is now a percentage (×100) like every other quote path, and guarded against
   a zero open price. Upstream streamed a fraction, so a 2% move showed as 0.02%.
   Assertions added in `streamer_test.go`. Worth sending upstream.
5. `monitor/yahoo/unary/trackpf-json.go` (new file): `GetJSON` reuses the authenticated
   Yahoo session for endpoints other than `/v7/finance/quote` (quoteSummary,
   fundamentals-timeseries), used by `internal/market/fundamentals.go`.

## Syncing

```sh
git clone https://github.com/achannarasappa/ticker /tmp/ticker && cd /tmp/ticker
git diff 3e659aad..origin/master -- internal/common internal/asset internal/monitor internal/sorter internal/cache test/websocket
```

Apply the diff with the path mapping above, re-run the sed, keep the
`trackpf:` changes, run `make test && make test-live`, and update the commit hash here.
If a cached struct's shape changes, bump `cacheKeyPrefix` in `internal/market/cache.go`.
