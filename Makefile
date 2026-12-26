# Kite Makefile
#
# Cross-platform build, test and docs targets.
# Works with GNU make on Linux, macOS and Windows (cmd.exe, PowerShell or Git Bash).
#
# Usage: make help

# Use cmd.exe whenever make runs on Windows so recipes never depend on which
# POSIX shell (if any) happens to be on PATH.
ifeq ($(OS),Windows_NT)
SHELL := cmd.exe
endif

.DEFAULT_GOAL := help

GO ?= go
APP := kite-mcp
GENDOCS := gendocs

BIN_DIR ?= bin
DIST_DIR ?= dist
PLATFORMS ?= linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

HOST_OS := $(shell $(GO) env GOOS)
HOST_ARCH := $(shell $(GO) env GOARCH)
HOST_EXE := $(if $(filter windows,$(HOST_OS)),.exe,)

VERSION ?= 0.1.2
GO_BUILD_FLAGS ?= -trimpath -ldflags "-X github.com/bizbox-asia/kite/pkg/kite.Version=$(VERSION)"
TEST_TIMEOUT ?= 10m
RACE_TIMEOUT ?= 20m

# Exported so target-specific values are visible to the `go` command on every platform.
export GOOS GOARCH CGO_ENABLED

.PHONY: help build build-gendocs cross install doctor test test-mcp race fmt fmt-check vet lint docs docs-check tidy check clean

## help: show available targets
help:
	@echo Kite targets:
	@echo   help                    Show this help
	@echo   build                   Build $(BIN_DIR)/$(APP)$(HOST_EXE) for the host ($(HOST_OS)/$(HOST_ARCH))
	@echo   build-gendocs          Build $(BIN_DIR)/$(GENDOCS)$(HOST_EXE) for the host
	@echo   cross                   Cross-build $(APP) for every platform in PLATFORMS into $(DIST_DIR)/OS-ARCH/
	@echo   cross-OS-ARCH           Cross-build one platform, e.g. make cross-linux-amd64
	@echo   install                 go install ./cmd/$(APP)
	@echo   doctor                  Check the local environment and auto-fix safe problems (DOCTOR_ARGS optional)
	@echo   test                    Run all tests (timeout $(TEST_TIMEOUT))
	@echo   test-mcp                Run pkg/mcp tests verbosely
	@echo   race                    Run all tests with the race detector (timeout $(RACE_TIMEOUT))
	@echo   fmt                     Format all Go files with gofmt
	@echo   fmt-check               Fail if gofmt reports unformatted files
	@echo   vet                     Run go vet ./...
	@echo   lint                    fmt-check + vet + docs-check
	@echo   docs                    Regenerate docs/TOOLS.md
	@echo   docs-check              Verify docs/TOOLS.md is up to date
	@echo   tidy                    Run go mod tidy
	@echo   check                   lint + test
	@echo   clean                   Remove $(BIN_DIR)/ and $(DIST_DIR)/
	@echo   PLATFORMS             $(PLATFORMS)

## build: host binary
build: CGO_ENABLED := 0
build:
	@echo build $(BIN_DIR)/$(APP)$(HOST_EXE)
	@$(GO) build $(GO_BUILD_FLAGS) -o $(BIN_DIR)/$(APP)$(HOST_EXE) ./cmd/$(APP)

## build-gendocs: host docs generator
build-gendocs: CGO_ENABLED := 0
build-gendocs:
	@echo build $(BIN_DIR)/$(GENDOCS)$(HOST_EXE)
	@$(GO) build $(GO_BUILD_FLAGS) -o $(BIN_DIR)/$(GENDOCS)$(HOST_EXE) ./cmd/$(GENDOCS)

# Generate one cross-compile rule per entry in PLATFORMS ("<os>/<arch>").
define define_cross_target
cross-$(subst /,-,$(1)): GOOS := $(word 1,$(subst /, ,$(1)))
cross-$(subst /,-,$(1)): GOARCH := $(word 2,$(subst /, ,$(1)))
cross-$(subst /,-,$(1)): CGO_ENABLED := 0
cross-$(subst /,-,$(1)):
	@echo build $(DIST_DIR)/$(subst /,-,$(1))/$(APP)$(if $(filter windows,$(word 1,$(subst /, ,$(1)))),.exe,)
	@$(GO) build $(GO_BUILD_FLAGS) -o $(DIST_DIR)/$(subst /,-,$(1))/$(APP)$(if $(filter windows,$(word 1,$(subst /, ,$(1)))),.exe,) ./cmd/$(APP)
endef

$(foreach p,$(PLATFORMS),$(eval $(call define_cross_target,$(p))))

CROSS_TARGETS := $(foreach p,$(PLATFORMS),cross-$(subst /,-,$(p)))
.PHONY: $(CROSS_TARGETS)

## cross: build every platform in PLATFORMS
cross: $(CROSS_TARGETS)

## install: install kite-mcp into GOPATH/bin
install: CGO_ENABLED := 0
install:
	$(GO) install ./cmd/$(APP)

## doctor: check the local environment and auto-fix safe problems
doctor:
	$(GO) run ./cmd/$(APP) doctor $(DOCTOR_ARGS)

## test: full test suite
test:
	$(GO) test ./... -count=1 -timeout $(TEST_TIMEOUT)

## test-mcp: MCP package tests
test-mcp:
	$(GO) test ./pkg/mcp/ -v -count=1 -timeout $(TEST_TIMEOUT)

## race: race detector
race:
	$(GO) test -race ./... -count=1 -timeout $(RACE_TIMEOUT)

## fmt: format sources
fmt:
	gofmt -w .

## fmt-check: fail on unformatted Go files
fmt-check:
	@$(if $(shell gofmt -l .),echo gofmt reports unformatted files: && gofmt -l . && exit 1,echo gofmt clean)

## vet: go vet
vet:
	$(GO) vet ./...

## lint: fmt-check + vet + docs-check
lint: fmt-check vet docs-check

## docs: regenerate docs/TOOLS.md
docs:
	$(GO) run ./cmd/gendocs

## docs-check: verify docs/TOOLS.md is current
docs-check:
	$(GO) run ./cmd/gendocs -check

## tidy: go mod tidy
tidy:
	$(GO) mod tidy

## check: lint + test
check: lint test

ifeq ($(OS),Windows_NT)
## clean: remove build outputs
clean:
	@if exist $(BIN_DIR) rmdir /S /Q $(BIN_DIR)
	@if exist $(DIST_DIR) rmdir /S /Q $(DIST_DIR)
else
## clean: remove build outputs
clean:
	rm -rf $(BIN_DIR) $(DIST_DIR)
endif
