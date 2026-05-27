APP_NAME := serverlite
GO ?= go
NPM ?= npm
GO_FILES := $(shell find . -name '*.go' -not -path './web/*' -not -path './internal/webui/dist/*')

.PHONY: test lint fmt api-docs install-hooks build test-integration frontend-build backend-build clean

test: frontend-build
	$(GO) test ./...
	cd web && $(NPM) run typecheck

lint: frontend-build
	test -z "$$(gofmt -s -l $(GO_FILES))"
	golangci-lint run ./...
	cd web && $(NPM) run typecheck

fmt:
	gofmt -s -w $(GO_FILES)

api-docs:
	$(GO) run ./cmd/api-docs

install-hooks:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/install-hooks.ps1

frontend-build:
	cd web && $(NPM) run build
	rm -rf internal/webui/dist
	mkdir -p internal/webui/dist
	cp -R web/dist/. internal/webui/dist/

backend-build: frontend-build
	mkdir -p dist
	$(GO) build -trimpath -ldflags "-s -w" -o dist/$(APP_NAME) ./cmd/serverlite

build: frontend-build backend-build

test-integration:
	$(GO) test -tags=integration ./...

clean:
	rm -rf dist web/dist internal/webui/dist
