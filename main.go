// trackpf is a desktop portfolio tracker built on ticker's quote and
// position engine, with a Wails (Go + web UI) front end and SQLite storage.
package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"trackpf/internal/db"
	"trackpf/internal/engine"
	"trackpf/internal/history"
	"trackpf/internal/market"
	"trackpf/internal/services"
)

// Set at build time with -ldflags "-X main.version=... -X main.sourceURL=...".
// sourceURL is shown in About so recipients of a binary can get the source (GPL-3.0).
var (
	version   = "dev"
	sourceURL = ""
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

// EventDataChanged tells the UI which kind of data changed so it can refetch.
// Payload: "watchlists" | "portfolios" | "settings".
const EventDataChanged = "data:changed"

func init() {
	application.RegisterEvent[string](EventDataChanged)
	application.RegisterEvent[[]engine.Quote](engine.EventQuotes)
	application.RegisterEvent[engine.Valuations](engine.EventValuations)
	application.RegisterEvent[engine.Status](engine.EventStatus)
}

func main() {
	logger := log.New(os.Stderr, "trackpf: ", log.LstdFlags)

	path, err := db.DefaultPath()
	if err != nil {
		logger.Fatal(err)
	}
	store, err := db.Open(context.Background(), path)
	if err != nil {
		logger.Fatal(err)
	}
	defer store.Close()

	cache := market.NewCache(store.Queries, logger)
	if err := cache.Prune(context.Background()); err != nil {
		logger.Printf("prune cache: %v", err)
	}
	lookup := market.NewLookup(cache, market.DefaultEndpoints())

	// Emitters and callbacks are created before the app/window exist; set below.
	var (
		app    *application.App
		window *application.WebviewWindow
	)
	emit := func(name string, data any) {
		if app != nil {
			app.Event.Emit(name, data)
		}
	}

	quotes := engine.New(engine.Config{
		DB:     store,
		Cache:  cache,
		Logger: log.New(os.Stderr, "engine: ", log.LstdFlags),
		Emit:   emit,
	})

	notify := func(c services.Change) {
		quotes.Notify(c)
		emit(EventDataChanged, string(c))
	}

	app = application.New(application.Options{
		Name:        "trackpf",
		Description: "Stock & crypto portfolio tracker",
		Services: []application.Service{
			application.NewService(services.NewAppService(store, version, sourceURL)),
			application.NewService(services.NewSettingsService(store, notify)),
			application.NewService(services.NewSymbolService(store, lookup)),
			application.NewService(services.NewWatchlistService(store, lookup, notify)),
			application.NewService(services.NewPortfolioService(store, lookup, notify)),
			application.NewService(engine.NewQuoteService(quotes)),
			application.NewService(history.New(store, lookup)),
			application.NewService(services.NewImportService(store, lookup, notify)),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Icon: appIcon,
		// One instance per database: a second launch focuses the existing window
		// instead of running a second quote engine against the same file.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "io.trackpf.app." + dbID(path),
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.Restore()
					window.Show()
					window.Focus()
				}
			},
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "trackpf",
		Width:            1280,
		Height:           800,
		MinWidth:         900,
		MinHeight:        600,
		BackgroundColour: application.NewRGB(10, 10, 10), // matches dark theme; avoids white flash
		URL:              "/",
	})

	if err := quotes.Start(context.Background()); err != nil {
		logger.Fatal(err)
	}
	defer quotes.Stop()

	if err := app.Run(); err != nil {
		logger.Fatal(err)
	}
}

// dbID shortens the database path into a stable D-Bus-safe name element.
// D-Bus rejects elements that start with a digit, hence the "db" prefix.
func dbID(path string) string {
	sum := sha256.Sum256([]byte(path))
	return "db" + hex.EncodeToString(sum[:6])
}
