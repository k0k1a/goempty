APP_NAME ?= app
DIST_DIR ?= dist
GOOS ?= $(shell go env GOOS)
GOARCH ?= $(shell go env GOARCH)
CGO_ENABLED ?= 0
GOPROXY ?= https://goproxy.cn,direct
LDFLAGS ?= -s -w

SHELL := /bin/sh
export GOPROXY
.DEFAULT_GOAL := help

.PHONY: help run build fmt test vet check test-integration wire docs docs-sync

help:
	@printf '%s\n' \
	  'make run               Run the application' \
	  'make build             Build $(DIST_DIR)/$(APP_NAME) (GOOS/GOARCH configurable)' \
	  'make fmt               Format Go source files' \
	  'make test              Run all tests' \
	  'make vet               Run go vet' \
	  'make check             Run tests, vet and build in order' \
	  'make test-integration  Run service tests (requires isolated services)' \
	  'make wire              Generate Wire code using Wire v0.7.0' \
	  'make docs              Generate Swagger documentation' \
	  'make docs-sync         Generate Swagger docs and update the bound Apifox project'

run:
	go run ./cmd/app

build:
	mkdir -p "$(DIST_DIR)"
	CGO_ENABLED=$(CGO_ENABLED) GOOS=$(GOOS) GOARCH=$(GOARCH) go build -v -trimpath -ldflags="$(LDFLAGS)" -o "$(DIST_DIR)/$(APP_NAME)" ./cmd/app

fmt:
	go fmt ./...

test:
	go test ./...

vet:
	go vet ./...

check:
	$(MAKE) test
	$(MAKE) vet
	go build ./...

test-integration:
	go test -count=1 ./internal/app ./integration-test

wire:
	go run github.com/google/wire/cmd/wire@v0.7.0 ./internal/app

docs:
	go run ./scripts/generate-api-docs

docs-sync: docs
	@project=$$(node -p "require('./.apifox/settings.json').projectId || process.exit(1)") && \
	module=$$(node -p "const {moduleId = 'default'} = require('./.apifox/settings.json'); moduleId || process.exit(1)") && \
	title=$$(node -p "require('./docs/swagger/swagger.json').info.title || process.exit(1)") && \
	apifox import --project "$$project" --format openapi --file docs/swagger/swagger.json \
		--module-map "$$title=$$module" --overwrite-mode overwrite
