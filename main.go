// trackpf is a desktop portfolio tracker built on ticker's quote and
// position engine, with a Wails (Go + web UI) front end and SQLite storage.
package main

import (
	"context"
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"trackpf/internal/db"
	"trackpf/internal/services"
)

// version is overridden at build time with -ldflags "-X main.version=..."
var version = "dev"

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	path, err := db.DefaultPath()
	if err != nil {
		log.Fatal(err)
	}
	store, err := db.Open(context.Background(), path)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	app := application.New(application.Options{
		Name:        "trackpf",
		Description: "Stock & crypto portfolio tracker",
		Services: []application.Service{
			application.NewService(services.NewAppService(store, version)),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "trackpf",
		Width:            1280,
		Height:           800,
		MinWidth:         900,
		MinHeight:        600,
		BackgroundColour: application.NewRGB(10, 10, 10), // matches dark theme; avoids white flash
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
