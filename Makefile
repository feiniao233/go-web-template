.DEFAULT_GOAL := run

.PHONY: run test build release clean swagger image compose-build

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || printf dev)
COMMIT ?= $(shell git rev-parse --verify HEAD 2>/dev/null || printf unknown)
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
IMAGE ?= service:local
RELEASE_GOOS ?= linux
RELEASE_GOARCH ?= amd64
FRONTEND_BUILD :=
-include frontend.mk
comma := ,
SWAGGER_DIRS := cmd/server,internal/httpapi$(if $(wildcard internal/note),$(comma)internal/note)
LDFLAGS := -X go-web-template/internal/buildinfo.Version=$(VERSION) -X go-web-template/internal/buildinfo.Commit=$(COMMIT) -X go-web-template/internal/buildinfo.BuildTime=$(BUILD_TIME)

run: $(FRONTEND_BUILD)
	go run -ldflags "$(LDFLAGS)" ./cmd/server

swagger:
	go tool swag init -d $(SWAGGER_DIRS) -g main.go --outputTypes json -o internal/httpapi/swagger

test:
	go test ./...

build: $(FRONTEND_BUILD)
	go build -trimpath -ldflags "$(LDFLAGS)" -o server ./cmd/server

release: $(FRONTEND_BUILD)
	mkdir -p dist
	CGO_ENABLED=0 GOOS=$(RELEASE_GOOS) GOARCH=$(RELEASE_GOARCH) go build -trimpath -ldflags "-s -w $(LDFLAGS)" -o dist/server ./cmd/server
	cd dist && sha256sum server > server.sha256

image:
	docker build --build-arg VERSION="$(VERSION)" --build-arg COMMIT="$(COMMIT)" \
		--build-arg BUILD_TIME="$(BUILD_TIME)" -t "$(IMAGE)" .

compose-build:
	VERSION="$(VERSION)" COMMIT="$(COMMIT)" BUILD_TIME="$(BUILD_TIME)" docker compose --profile app build app

clean:
	rm -f ./server ./dist/server ./dist/server.sha256
	rmdir ./dist 2>/dev/null || true
