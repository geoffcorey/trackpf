# trackpf

A desktop portfolio tracker with live stock and crypto prices. It runs on a Go
port of [ticker](https://github.com/achannarasappa/ticker)'s price feeds and
portfolio math, with a [Wails](https://wails.io) (Go + React) interface, and
stores everything in a local SQLite file. There are no accounts and no server.

- **Watchlists:** live price, change, day and 52-week ranges, volume, market
  cap, and a sparkline of today's prices. Drag rows to reorder.
- **Portfolios of purchase lots:** quantity, unit cost, fees and date per
  lot. Shows value, day change and total gain, all converted to your base
  currency.
- **Charts:** net worth and portfolio value over time, with cost basis
  shown alongside. Price history from 1 day to 5 years for any symbol.
  Allocation by holding and by asset type.
- **Ctrl+K** to jump to anything or look up any symbol.
- **Import** a ticker `~/.ticker.yaml`, or a CSV of lots.

Prices come from Yahoo Finance (stocks, ETFs, funds, FX, crypto as `BTC-USD`)
and Coinbase (crypto as `BTC.CB`, streamed live). Data may be delayed; this is
not investment advice.

## Install

Download a package from the releases page, or build one yourself (see
[Packaging](#packaging)).

| Platform        | File                                 | Notes                                                                                      |
| --------------- | ------------------------------------ | ------------------------------------------------------------------------------------------ |
| Debian/Ubuntu   | `trackpf_<ver>_amd64.deb`            | `sudo apt install ./trackpf_*.deb`                                                         |
| Fedora/openSUSE | `trackpf-<ver>-1.x86_64.rpm`         | `sudo dnf install ./trackpf-*.rpm`                                                         |
| Arch            | `trackpf-<ver>-1-x86_64.pkg.tar.zst` | `sudo pacman -U trackpf-*.pkg.tar.zst`                                                     |
| Any Linux       | `trackpf-<ver>-x86_64.AppImage`      | Bundles GTK and WebKit. `chmod +x` it, then run it                                         |
| Windows 10/11   | `trackpf-<ver>-windows-amd64.exe`    | Uses the built-in WebView2 runtime                                                         |
| macOS 12+       | `trackpf-<ver>-macos-universal.zip`  | Not signed by a registered developer. On first launch, right-click the app and choose Open |

The native Linux packages need GTK 3 and WebKit2GTK 4.1, which the package
manager installs automatically.

## Using it

1. Click **+** next to _Portfolios_ and add your lots. A lot's unit cost is
   in the asset's trading currency (for example EUR for `SAP.DE`).
2. Click **+** next to _Watchlists_ for symbols you don't own.
3. Choose your **base currency** in Settings. All totals are converted to it.

Symbols use Yahoo's format (`AAPL`, `VOO`, `7203.T`, `SAP.DE`, `EURUSD=X`,
`BTC-USD`). Add `.CB` for Coinbase prices (`BTC.CB`, `ETH.CB`). When you
import a ticker config, its `.X` crypto symbols are converted to `.CB`.

Your data lives in one SQLite file. Settings → About shows its location;
on Linux it's `~/.config/trackpf/trackpf.db`. Set `TRACKPF_DB=/path/to/file.db`
to use a different one. Each database runs as a single instance: launching
again just focuses the window that's already open.

## Development

Requirements:

- Go 1.27 or later
- Node 24 or later
- Linux only: GTK3 and WebKit2GTK 4.1 development packages, e.g.
  `libgtk-3-dev libwebkit2gtk-4.1-dev` on Debian/Ubuntu, or `webkit2gtk-4.1`
  on Arch

```sh
make tools        # install the wails3 CLI (used to generate bindings and packages)
make dev          # app window with hot-reloading UI
make test         # Go tests (ported ticker tests included)
make test-live    # end-to-end tests against the real Yahoo/Coinbase APIs
make lint
make build        # bin/trackpf
```

Wails v3.1 defaults to GTK4 / WebKitGTK 6.0 on Linux. This project builds with
`-tags gtk3` (the Makefile's default `TAGS`). Pass `TAGS=` to build for GTK4.

### Layout

| Path                 | What                                                                                        |
| -------------------- | ------------------------------------------------------------------------------------------- |
| `main.go`            | Wails app, window, service wiring                                                           |
| `internal/ticker/`   | Port of ticker's price feeds and portfolio math. See `UPSTREAM.md`                          |
| `internal/market/`   | Glue to ticker: SQLite cache, symbol routing, valuation, symbol lookup and history fetchers |
| `internal/engine/`   | Live price engine: one monitor for all symbols, pushes updates to the UI                    |
| `internal/history/`  | Price history cache and portfolio value over time                                           |
| `internal/services/` | Methods the UI calls (watchlists, portfolios, settings, import)                             |
| `internal/db/`       | SQLite, goose migrations, sqlc queries                                                      |
| `frontend/`          | React, Tailwind and shadcn/ui. `bindings/` is generated (`make bindings`)                   |
| `build/`             | Icons and packaging config                                                                  |

## Packaging

```sh
make package-linux     # .deb, .rpm, Arch package in bin/
make appimage          # AppImage in bin/ (downloads linuxdeploy on first run)
make package-windows   # Windows .exe (cross-compiles from Linux)
make package-darwin    # macOS universal .app zip (must run on macOS)
make icons             # re-render icons from build/appicon.svg
```

Versions come from the latest `vX.Y.Z` git tag, or `0.1.0+git<sha>` if there
is none. To release, push a `vX.Y.Z` tag. `.github/workflows/release.yml` then
builds every package and publishes a GitHub release.

## License

GPL-3.0 (see `LICENSE`), because trackpf includes code from
[ticker](https://github.com/achannarasappa/ticker) © Ani Channarasappa and
contributors. If you distribute binaries, you must also make the corresponding
source available. Pass `SOURCE_URL=<url>` when building and About will show
where to get it. The release workflow sets this automatically. Third-party
notices are in `internal/legal/NOTICES.txt` and in Settings → About.

## Screenshots

![Main screen](./screenshots/main.png)

![Portfolio screen](./screenshots/portfolio.png)

![Watchlists screen](./screenshots/watchlist.png)
