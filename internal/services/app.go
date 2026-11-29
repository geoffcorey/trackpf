// Package services holds the Go structs whose exported methods are callable
// from the frontend. Wails generates TypeScript bindings for them into
// frontend/bindings (run `make bindings`).
package services

import (
	"context"

	"trackpf/internal/db"
)

// AppService exposes app-level information to the UI.
type AppService struct {
	db      *db.DB
	version string
}

func NewAppService(d *db.DB, version string) *AppService {
	return &AppService{db: d, version: version}
}

// AppInfo is shown in the UI's status/about area.
type AppInfo struct {
	Version       string `json:"version"`
	DatabasePath  string `json:"databasePath"`
	SchemaVersion int64  `json:"schemaVersion"`
}

// Info returns the app version and database location.
func (s *AppService) Info(ctx context.Context) (AppInfo, error) {
	v, err := s.db.SchemaVersion(ctx)
	if err != nil {
		return AppInfo{}, err
	}
	return AppInfo{Version: s.version, DatabasePath: s.db.Path, SchemaVersion: v}, nil
}
