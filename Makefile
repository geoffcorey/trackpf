SHELL := /bin/bash
# Wails v3.1 defaults to GTK4/WebKitGTK 6.0 on Linux; this machine has the
# GTK3/WebKit2GTK 4.1 stack, so build with the gtk3 tag. Override with
# `make TAGS=` once webkitgtk-6.0 is installed.
TAGS     ?= gtk3
WAILS    ?= $(shell go env GOPATH)/bin/wails3
VITE_PORT ?= 9245
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
# Package version: the latest vX.Y.Z tag, or 0.1.0+git<sha> before the first tag.
PKG_VERSION ?= $(shell t=$$(git describe --tags --abbrev=0 --match 'v[0-9]*' 2>/dev/null); \
	if [ -n "$$t" ]; then echo $${t#v}; else echo "0.1.0+git$$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"; fi)
# Shown in About so binary recipients can get the source (GPL-3.0). Set when releasing.
SOURCE_URL ?=
GOARCH   ?= $(shell go env GOARCH)
# Numeric x.y.z for Windows/macOS version fields.
NUM_VERSION = $(firstword $(subst +, ,$(PKG_VERSION)))
LDFLAGS   = -s -w -X main.version=$(VERSION) -X 'main.sourceURL=$(SOURCE_URL)'
PKGARCH   = $(if $(filter arm64,$(GOARCH)),aarch64,$(if $(filter amd64,$(GOARCH)),x86_64,$(GOARCH)))
PKG_ENV   = VERSION=$(PKG_VERSION) GOARCH=$(GOARCH) SOURCE_URL=$(SOURCE_URL)
GOFLAGS_TAGS = $(if $(TAGS),-tags $(TAGS),)
PROD_TAGS    = -tags production$(if $(TAGS),$(comma)$(TAGS),)
comma := ,

.PHONY: dev run build bindings frontend sqlc test test-live lint tools clean icons legal package-linux appimage package-windows package-darwin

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

build: bindings frontend legal  ## production binary at bin/trackpf
	go build $(PROD_TAGS) -trimpath -ldflags "$(LDFLAGS)" -o bin/trackpf .

icons:      ## render build/appicon.svg to PNGs (needs rsvg-convert)
	rsvg-convert -w 1024 -h 1024 build/appicon.svg -o build/appicon.png
	for s in 16 32 48 64 128 256 512; do rsvg-convert -w $$s -h $$s build/appicon.svg -o build/linux/icons/$$s.png; done
	cp build/appicon.svg frontend/public/favicon.svg

legal:      ## embed the repository LICENSE into the binary
	cmp -s LICENSE internal/legal/LICENSE || cp LICENSE internal/legal/LICENSE

package-linux: build  ## .deb, .rpm and Arch packages in bin/
	$(PKG_ENV) $(WAILS) tool package -name trackpf_$(PKG_VERSION)_$(GOARCH) -format deb -config build/linux/nfpm.yaml -out bin
	$(PKG_ENV) $(WAILS) tool package -name trackpf-$(PKG_VERSION)-1.$(PKGARCH) -format rpm -config build/linux/nfpm.yaml -out bin
	$(PKG_ENV) $(WAILS) tool package -name trackpf-$(PKG_VERSION)-1-$(PKGARCH) -format archlinux -config build/linux/nfpm.yaml -out bin

appimage: build  ## portable AppImage in bin/ (downloads linuxdeploy on first run)
	rm -rf build/linux/appimage && mkdir -p build/linux/appimage
	cp bin/trackpf build/linux/appimage/trackpf
	cp build/linux/icons/256.png build/linux/appimage/trackpf.png
	cd build/linux/appimage && $(WAILS) generate appimage -binary trackpf -icon trackpf.png \
		-desktopfile ../trackpf.desktop -outputdir ../../../bin -builddir work
	mv bin/trackpf-$(PKGARCH).AppImage bin/trackpf-$(PKG_VERSION)-$(PKGARCH).AppImage

run: build
	./bin/trackpf

test:
	go test $(GOFLAGS_TAGS) ./...

test-live:  ## hit real Yahoo/Coinbase APIs end to end
	go test -tags live$(if $(TAGS),$(comma)$(TAGS),) -run Live -v -count=1 ./internal/market/ ./internal/engine/ ./internal/history/

lint:
	go vet $(GOFLAGS_TAGS) ./...
	cd frontend && npm run lint

package-windows: bindings frontend legal  ## Windows .exe (cross-compiles; no cgo needed). Needs WebView2 (built into Win10/11)
	sed 's/@VERSION@/$(NUM_VERSION)/g' build/windows/info.json.in > build/windows/info.json
	sed 's/@VERSION@/$(NUM_VERSION)/g' build/windows/wails.exe.manifest.in > build/windows/wails.exe.manifest
	$(WAILS) generate syso -arch amd64 -icon build/windows/icon.ico -manifest build/windows/wails.exe.manifest \
		-info build/windows/info.json -out trackpf_windows_amd64.syso
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags production -trimpath -ldflags "$(LDFLAGS) -H windowsgui" \
		-o bin/trackpf-$(PKG_VERSION)-windows-amd64.exe . ; status=$$?; rm -f trackpf_windows_amd64.syso; exit $$status

package-darwin: bindings frontend legal  ## macOS universal .app zipped (run on macOS; unsigned)
	@test "$$(go env GOOS)" = darwin || { echo "package-darwin must run on macOS"; exit 1; }
	CGO_ENABLED=1 GOARCH=arm64 go build -tags production -trimpath -ldflags "$(LDFLAGS)" -o bin/trackpf-darwin-arm64 .
	CGO_ENABLED=1 GOARCH=amd64 go build -tags production -trimpath -ldflags "$(LDFLAGS)" -o bin/trackpf-darwin-amd64 .
	rm -rf bin/trackpf.app && mkdir -p bin/trackpf.app/Contents/MacOS bin/trackpf.app/Contents/Resources
	$(WAILS) tool lipo -output bin/trackpf.app/Contents/MacOS/trackpf -input bin/trackpf-darwin-arm64 -input bin/trackpf-darwin-amd64
	cp build/darwin/icons.icns bin/trackpf.app/Contents/Resources/icons.icns
	sed 's/@VERSION@/$(NUM_VERSION)/g' build/darwin/Info.plist.in > bin/trackpf.app/Contents/Info.plist
	codesign --force --deep --sign - bin/trackpf.app  # ad-hoc signature; Gatekeeper still warns
	cd bin && ditto -c -k --keepParent trackpf.app trackpf-$(PKG_VERSION)-macos-universal.zip

clean:
	rm -rf bin
	find frontend/dist -mindepth 1 ! -name .keep -delete
