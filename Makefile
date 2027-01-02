# Every worktree uses the cache of the main checkout, so Go downloads and builds each module once.
export ZCACHE := $(abspath $(dir $(shell git rev-parse --path-format=absolute --git-common-dir))/.cache)
export ZGID := $(shell id -g)
export ZUID := $(shell id -u)

# Google sends the login back to this port, so only zing auth gmail publishes it.
GMAIL_PORT = $(if $(findstring auth gmail,$(ARGS)),--publish 127.0.0.1:8085:8085)
GO_FILES = $$(find . -name "*.go" -not -path "./.*")
# make install builds zing for the host, which is not always Linux.
HOST_ARCH = $(subst aarch64,arm64,$(subst x86_64,amd64,$(shell uname -m)))
HOST_OS = $(shell uname -s | tr A-Z a-z)
PLATFORMS = darwin/amd64 darwin/arm64 linux/amd64 linux/arm64
RUN = docker compose run --rm dev
VERSION = $(patsubst v%,%,$(shell git describe --tags --always --dirty))

.DEFAULT_GOAL := help
.PHONY: app down fmt help install lint logs release shell test tidy up vuln zing

# Docker makes a missing folder as root, and then Go cannot write to it.
app fmt install lint release shell test tidy up vuln zing: | $(ZCACHE)

$(ZCACHE):
	mkdir -p $@

# Wails needs the tag purego to work without C. The tag production leaves out its tools for developers.
app: ## Build the desktop app for the host into .bin/zing-app
	$(RUN) env CGO_ENABLED=0 GOARCH=$(HOST_ARCH) GOOS=$(HOST_OS) go build -tags purego,production -o .bin/zing-app ./cmd/zing-app

down: ## Stop zingd
	docker compose down

fmt: ## Format all Go files
	$(RUN) gofmt -w $(GO_FILES)

help: ## List the targets
	@grep -E '^[a-z]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  make %-7s %s\n", $$1, $$2}'

# go build keeps an up-to-date file as it is, but bin/zing compares its time with the Go files.
install: ## Build zing for the host into .bin/zing, for bin/zing
	$(RUN) env CGO_ENABLED=0 GOARCH=$(HOST_ARCH) GOOS=$(HOST_OS) go build -o .bin/zing ./cmd/zing
	touch .bin/zing

lint: ## Check formatting and run go vet
	$(RUN) sh -c 'test -z "$$(gofmt -l $(GO_FILES))" || { gofmt -l $(GO_FILES); exit 1; }; go vet ./... && GOOS=darwin go vet ./... && CGO_ENABLED=0 go vet -tags purego ./cmd/zing-app && CGO_ENABLED=0 GOOS=darwin go vet -tags purego ./cmd/zing-app'

logs: ## Follow the zingd logs
	docker compose logs -f zingd

# The time of the commit, not of the build, so the same commit always gives the same archives.
release: ## Build the archives for a release into dist/
	$(RUN) env SOURCE_DATE_EPOCH=$(shell git log -1 --format=%ct) sh bin/release.sh "$(VERSION)" $(PLATFORMS)

shell: ## Open a shell in the Go container
	$(RUN) bash

test: ## Run all tests
	$(RUN) go test ./...
	sh bin/install-test.sh
	sh bin/make-test.sh
	sh bin/public-export-test.sh
	sh bin/test.sh
	bash integrations/bash/test.sh
	sh integrations/claude-code/test.sh
	sh integrations/test.sh
	sh integrations/vscode/test.sh
	docker compose run --rm zsh bash integrations/zsh/test.sh

tidy: ## Update go.mod and go.sum
	$(RUN) go mod tidy

up: ## Start zingd in the background
	docker compose up -d zingd

vuln: ## Look for known security problems in the dependencies
	$(RUN) go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...

zing: ## Run the CLI, for example: make zing ARGS=count
	docker compose run --rm $(GMAIL_PORT) dev go run ./cmd/zing $(ARGS)
