# trackpf: Desktop Portfolio Tracker Built on `ticker`

## 1. Decisions (2026-11-29)

| Topic | Decision |
|---|---|
| App type | **Desktop GUI only.** Built with Wails v3 (Go backend + React UI in a native webview). One executable: no server, no browser, no open ports, no CLI/TUI. |
| Storage | **SQLite**, a single file at `$XDG_CONFIG_HOME/trackpf/trackpf.db` (the OS equivalent on macOS and Windows). Override with `TRACKPF_DB`. |
| Users | **None.** Single local user: no registration, login or sessions. |
| Currency | One base currency (stored in `settings`). All portfolios are valued in it, using ticker's FX conversion. |
| Holdings model | Open lots only, like ticker: symbol, quantity, unit cost, fixed cost. No sells, transaction ledger or realized gains. |

## 2. What we take from `ticker`

[`achannarasappa/ticker`](https://github.com/achannarasappa/ticker) is GPL-3.0 licensed.

| Layer | Package | Keep? |
|---|---|---|
| Domain types (`Lot`, `AssetQuote`, `Position`, `CurrencyRates`, `AssetGroup`) | `internal/common` | **Keep** (adapted) |
| Quote providers: Yahoo (unary HTTP + cookie/crumb session), Coinbase (poller + WebSocket streamer) | `internal/monitor/...` | **Keep** |
| Position math (cost basis, day/total change, weights, summary) and currency conversion | `internal/asset` | **Keep** |
| Session cache | `internal/cache` | Keep, backed by the SQLite `kv_cache` table |
| YAML config, Cobra CLI, Bubble Tea TUI, lipgloss styles, printing | `cmd`, `internal/cli`, `internal/ui`, `internal/print` | **Drop**: replaced by the DB and the GUI |

- The code lives under `internal/`, so other modules can't import it. It is copied into `internal/ticker/`, mirroring upstream paths with only import paths rewritten, so syncs stay mechanical. All trackpf-specific glue lives in `internal/market` (see `UPSTREAM.md`).
- **GPL-3.0:** a desktop binary is distribution. trackpf must be GPL-3.0, and source must accompany any binaries we hand out.
- Yahoo's API is unofficial. We hide providers behind an interface so a paid provider can be swapped in later.

## 3. Architecture

```
┌───────────────────────── trackpf (single binary) ─────────────────────────┐
│                                                                            │
│  Native window (WebKitGTK / WKWebView / WebView2)                          │
│  ┌──────────────────────────────────────────────┐                          │
│  │ React 19 + Vite + TS + Tailwind v4 + shadcn  │                          │
│  │ TanStack Query (calls) + Zustand (live ticks)│                          │
│  └──────────┬──────────────────────▲────────────┘                          │
│   generated │ TS bindings          │ Wails events                          │
│   (Call)    ▼                      │ ("quotes", "portfolio")               │
│  ┌──────────────────────────────────────────────┐   ┌──────────────────┐   │
│  │ services/  (exported methods = UI API)       │──▶│ SQLite (modernc, │   │
│  │  AppService, SettingsService,                │   │ pure Go, WAL)    │   │
│  │  WatchlistService, PortfolioService,         │   └──────────────────┘   │
│  │  SymbolService                               │                          │
│  └──────────┬───────────────────────────────────┘                          │
│             ▼                                                              │
│  ┌──────────────────────────────────────────────┐                          │
│  │ Quote engine (ported ticker monitors)        │──▶ Yahoo / Coinbase      │
│  │ symbol set = all watchlists ∪ all lots       │                          │
│  │ on update → recompute positions → Emit       │                          │
│  └──────────────────────────────────────────────┘                          │
└────────────────────────────────────────────────────────────────────────────┘
```

- **No HTTP API.** The UI calls Go methods directly through Wails-generated TypeScript bindings (`frontend/bindings`, regenerated with `make bindings`). Go pushes live data to the UI with `app.Event.Emit`.
- **Quote engine.** One ticker `Monitor` per app. Its symbol set is the union of every watchlist and every lot, re-applied via `SetAssetGroup` whenever the user edits them. Ticker's `SetOnUpdate` callbacks feed position recomputation. Results are emitted as events, throttled to about 4 per second.
- Polling slows down when the window is minimized or hidden, and when markets are closed.

### Tech stack
- **Go 1.27**, **Wails v3.1**.
  - On Linux, Wails defaults to GTK4/WebKitGTK 6.0. This machine has GTK3/WebKit2GTK 4.1, so we build with `-tags gtk3` (the default `TAGS` in the Makefile).
- **SQLite** via `modernc.org/sqlite` (pure Go). Migrations with `goose` (embedded SQL, dialect `sqlite3`). Queries with `sqlc` (engine `sqlite`).
- **UI:** React 19, Vite 8, TypeScript, Tailwind v4, shadcn/ui (Radix, Nova preset, Geist font), lucide icons, TanStack Query and Table, Zustand, Recharts and `lightweight-charts`, `cmdk`, `dnd-kit`, `@number-flow/react`, react-hook-form + zod.
- Routing inside the window uses `react-router` with a memory or hash router.

## 4. Data model (SQLite)

```sql
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);       -- done (00001)
-- keys: base_currency, refresh_interval_s, theme, density, default_sort, show_fundamentals...

CREATE TABLE symbols (                       -- metadata cache
  symbol TEXT PRIMARY KEY,                   -- 'AAPL', 'BTC-USD.CB'
  source TEXT NOT NULL,                      -- 'yahoo' | 'coinbase'
  name TEXT, exchange TEXT, currency TEXT, asset_class TEXT,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE watchlists (
  id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE, position INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE watchlist_items (
  watchlist_id INTEGER NOT NULL REFERENCES watchlists ON DELETE CASCADE,
  symbol TEXT NOT NULL REFERENCES symbols,
  position INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (watchlist_id, symbol)
);

CREATE TABLE portfolios (
  id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE, position INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE lots (
  id INTEGER PRIMARY KEY,
  portfolio_id INTEGER NOT NULL REFERENCES portfolios ON DELETE CASCADE,
  symbol TEXT NOT NULL REFERENCES symbols,
  quantity TEXT NOT NULL,     -- decimal strings: exact storage, parsed in Go
  unit_cost TEXT NOT NULL,
  fixed_cost TEXT NOT NULL DEFAULT '0',
  acquired_on TEXT, notes TEXT,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX lots_portfolio ON lots(portfolio_id);

CREATE TABLE kv_cache (key TEXT PRIMARY KEY, value BLOB NOT NULL, expires_at INTEGER NOT NULL); -- Yahoo session etc.

CREATE TABLE quote_daily (symbol TEXT, day TEXT, close REAL, PRIMARY KEY (symbol, day));  -- done (00004)
CREATE TABLE history_meta (symbol TEXT PRIMARY KEY, currency TEXT, from_day TEXT, fetched_at INTEGER);
-- No portfolio_snapshots table: value over time is computed on demand from
-- lots × daily closes × daily FX (EURUSD=X etc.), so editing or back-dating a
-- lot corrects history automatically.
```

## 5. Project layout

```
trackpf/
├── main.go                    # Wails app, window, service registration, DB open
├── internal/
│   ├── db/                    # Open/migrate SQLite; migrations/*.sql; queries/*.sql; gen/ (sqlc)
│   ├── services/              # UI-facing API (exported methods → TS bindings)
│   └── engine/                # quote engine: symbol set, monitor lifecycle, event emit
│   ├── ticker/                # ← ported ticker (GPL-3.0): common, asset, monitor/**, sorter
│   └── market/                # trackpf glue: SQLite Cache, ResolveSymbol/BuildAssetGroup,
│                              #   NewMonitor (prod endpoints), Valuate (base-currency positions)
├── frontend/                  # React app; dist/ embedded; bindings/ generated
├── Makefile                   # dev, build, bindings, sqlc, test, lint, tools
├── UPSTREAM.md                # ticker commit + local modifications
└── LICENSE                    # GPL-3.0
```

## 6. Service API (what the UI can call)

| Service | Methods |
|---|---|
| `AppService` | `Info()`: version, DB path, schema version (**done**) |
| `SettingsService` | `Get()`, `Update(Settings)` (base currency, refresh interval, theme, columns) |
| `SymbolService` | `Search(q)`: autocomplete via Yahoo search plus the local cache; `Validate(symbol)` |
| `WatchlistService` | `List()`, `Create(name)`, `Rename(id,name)`, `Delete(id)`, `Reorder(ids)`, `SetItems(id, symbols[])`, `AddItem`, `RemoveItem` |
| `PortfolioService` | `List()` (with summaries), `Get(id)` (positions + lots), `Create`, `Rename`, `Delete`, `Reorder`, `AddLot`, `UpdateLot`, `DeleteLot`, `ImportTickerYAML(path)`, `ImportCSV(path)`, `History(id, range)` |
| `QuoteService` | `Snapshot()`: latest quotes for initial render; `Chart(symbol, range)` |

| Event | Payload |
|---|---|
| `quotes` | changed `AssetQuote`s, keyed by symbol |
| `portfolio` | recomputed summary + positions per portfolio |
| `engine:status` | market state (pre/open/post/closed), last update time, provider errors |

Native dialogs (Wails) are used for file pickers (import), delete confirmations, and an "About" window.

## 7. UI

- **App shell:** collapsible sidebar listing Portfolios and Watchlists (drag to reorder, "+" to add). Top bar has a ⌘K symbol search, a market-status pill, a last-updated indicator, and a theme toggle. Dark by default.
- **Dashboard:**
  - Stat cards: total value, day change, total gain, cost basis. Numbers animate.
  - Value-over-time area chart (1D/1W/1M/YTD/1Y/All), allocation donut, top movers.
- **Portfolio view:**
  - Positions table: symbol, price, day change, quantity, average cost, market value, total gain, weight, and a sparkline. Sortable with a column picker.
  - A row expands to show its lots, with inline editing and an "Add lot" dialog.
- **Watchlist view:** dense quote table with drag-and-drop order, day-range and 52-week-range bars, volume, and market cap.
- **Settings:** base currency, refresh interval, density, default sort, import from ticker YAML or CSV, open the data folder.
- **Live feel:**
  - Price cells flash green or red on each tick. Tabular numerals so digits don't jitter.
  - ▲/▼ glyphs alongside color, so color isn't the only cue.
  - Skeleton loaders, optimistic updates.

## 8. Phases

| # | Phase | Status |
|---|---|---|
| 0 | Scaffold: Wails v3 + React/Tailwind/shadcn, SQLite + goose + sqlc, Makefile, CI | **done** |
| 1 | Port ticker core into `internal/ticker`, `internal/market` glue, `kv_cache` (SQLite) cache, live E2E test | **done** |
| 2 | Schema + services for watchlists, portfolios and lots; symbol search/verify; settings; CRUD UI (sidebar, watchlist, portfolio, lot dialog, settings) | **done** |
| 3 | Quote engine + events; live watchlist and portfolio tables; status indicator | **done** |
| 4 | Charts (net worth / portfolio value over time, symbol price, sparklines), allocation, symbol page, ⌘K palette, ticker YAML/CSV import | **done** |
| 5 | Packaging: .deb/.rpm/Arch + AppImage (verified), Windows .exe (cross-compiled), macOS universal .app (CI only, untested); icon; single instance; GPL notices + source URL; README; release workflow | **done** |

## 9. Testing
- **Ported ticker packages:** keep upstream's Ginkgo/Gomega tests.
- **DB and services:** Go tests against a temp-file SQLite (fast, no containers).
- **Engine:** a fake provider checks symbol-set updates, recomputation and event throttling.
- **Frontend:** Vitest + Testing Library, with a mocked bindings module.

## 10. Engine semantics inherited from ticker (decide in Phase 2/3)
- **Lot unit cost is in the asset's trading currency.** It is converted to the base currency at the *current* FX rate, not the rate on the purchase date. The add-lot dialog must label the currency, e.g. "Unit cost (EUR)".
- **FX rates arrive asynchronously.** A quote with rate 0 is left unconverted. The engine should hold back portfolio totals until every needed rate is present, so currencies are never mixed in a sum.
- **Watchlists:** show native-currency prices (raw quotes). Only portfolios are converted to the base currency.
- **Symbols:** stored upper-cased. `XXX.CB` = Coinbase, everything else = Yahoo. Ticker's `.X` symbols are rewritten to `.CB` or a Yahoo symbol on YAML import.
- **Yahoo `shortName` quirks:** some names come padded (e.g. `"SAP SE   I"`). Trim, or prefer `longName`, in the UI layer.
- **Summary day-change %** is `dayChange / currentValue` (ticker's formula), not `/ previousValue`. Small difference; revisit if it matters.

## 11. Risks
1. Yahoo reliability and terms of service (see §2).
2. GPL-3.0 obligations when distributing binaries.
3. Wails v3 on Linux: the GTK4 default needs `webkitgtk-6.0`. We use the `gtk3` tag until that's installed or GTK4 becomes required.
