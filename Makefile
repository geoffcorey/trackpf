SHELL := /bin/bash
# Wails v3.1 defaults to GTK4/WebKitGTK 6.0 on Linux; this machine has the
# GTK3/WebKit2GTK 4.1 stack, so build with the gtk3 tag. Override with
# `make TAGS=` once webkitgtk-6.0 is installed.
TAGS     ?= gtk3
WAILS    ?= $(shell go env GOPATH)/bin/wails3
VITE_PORT ?= 9245
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
GOFLAGS_TAGS = $(if $(TAGS),-tags $(TAGS),)
PROD_TAGS    = -tags production$(if $(TAGS),$(comma)$(TAGS),)
comma := ,

.PHONY: dev run build bindings frontend sqlc test test-live lint tools clean

tools:      ## install the wails3 CLI (used only for binding generation)
	go install $(GOFLAGS_TAGS) github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0

bindings:   ## regenerate frontend/bindings from Go services
	$(WAILS) generate bindings -f "$(GOFLAGS_TAGS)" -clean=true -ts -i

sqlc:       ## regenerate typed queries from internal/db/queries
	go tool sqlc generate

frontend:   ## build the UI into frontend/dist (embedded by main.go)
	cd frontend && npm ci && npm run build
	touch frontend/dist/.keep

dev: bindings  ## hot-reload UI (Vite) inside a dev build of the app window
	@trap 'kill 0' EXIT; \
	(cd frontend && WAILS_VITE_PORT=$(VITE_PORT) npm run dev) & \
	until curl -s -o /dev/null http://127.0.0.1:$(VITE_PORT); do sleep 0.2; done; \
	FRONTEND_DEVSERVER_URL=http://127.0.0.1:$(VITE_PORT) go run $(GOFLAGS_TAGS) .

build: bindings frontend  ## production binary at bin/trackpf
	go build $(PROD_TAGS) -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/trackpf .

run: build
	./bin/trackpf

test:
	go test $(GOFLAGS_TAGS) ./...

test-live:  ## hit real Yahoo/Coinbase APIs end to end
	go test -tags live$(if $(TAGS),$(comma)$(TAGS),) -run Live -v -count=1 ./internal/market/ ./internal/engine/ ./internal/history/

lint:
	go vet $(GOFLAGS_TAGS) ./...
	cd frontend && npm run lint

clean:
	rm -rf bin
	find frontend/dist -mindepth 1 ! -name .keep -delete
