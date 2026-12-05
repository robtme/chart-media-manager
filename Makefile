CLI       := bin/cli
APP_DIR   := cmd/cmm
# A passed-but-empty VERSION= (e.g. an unset CI tag flowing through Docker --build-arg) would
# otherwise embed an empty main.version. override + $(or) coerces empty/unset to vDEV.
override VERSION := $(or $(strip $(VERSION)),vDEV)

GO        := go
# Pinned: a betteralign release can require a Go version newer than the builder image.
BETTERALIGN := v0.15.0
# Pinned to match .github/workflows/go-lint.yml, so local and CI report the same findings.
GOLANGCI  := v2.15.0
# Pinned to match .github/workflows/go-lint.yml, so `make format` matches CI's formatting.
GOFUMPT   := v0.11.0
# Read from go.mod, as CI does, so the CLI and library match.
WAILS_VERSION = $(shell $(GO) list -m -f '{{.Version}}' github.com/wailsapp/wails/v3)
LDFLAGS   := -s -w -X main.version=$(VERSION)
GOBUILD   := CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)"
# On macOS `package` builds the .app bundle; elsewhere it builds installers, so a plain build is used.
# The Taskfiles add -s -w and the version ldflag (VERSION) themselves, and run the frontend build.
WAILSBUILD := wails3 task $(if $(filter Darwin,$(shell uname -s)),package,build) VERSION=$(VERSION)

# need <tool>: abort with an install hint when a required tool is missing.
need = command -v $(1) >/dev/null 2>&1 || { echo "$(1) not found, run 'make setup'"; exit 1; }

.DEFAULT_GOAL := cli
.PHONY: dev cli app prod prod-cli align clean format lint lint-fix nil test tidy setup-prod setup-app setup help

dev: ## Desktop app with hot reload (wails3 dev)
	@$(call need,wails3)
	@cd $(APP_DIR) && wails3 task dev

cli: ## Default: fast CLI build, no struct alignment
	@$(call need,$(GO))
	@echo "Building $(CLI)..."
	@mkdir -p bin
	@$(GOBUILD) -o $(CLI) ./cmd/cli

app: ## Desktop app build, no struct alignment
	@$(call need,wails3)
	@echo "Building desktop app..."
	@mkdir -p bin
	@cd $(APP_DIR) && $(WAILSBUILD)
	@cp -R $(APP_DIR)/bin/. bin/

prod: ## Production desktop app + CLI: struct-aligned (working tree untouched)
	@$(call need,wails3)
	@$(call need,npm)
	@$(call need,betteralign)
	@$(MAKE) --no-print-directory align SRC="cmd internal pkg go.mod go.sum"
	@echo "Building desktop app..."
# The copy skips node_modules; the Taskfile installs them and builds the frontend there.
	@cd build/$(APP_DIR) && $(WAILSBUILD)
	@cp -R build/$(APP_DIR)/bin/. bin/
	@echo "Building $(CLI)..."
	@cd build && $(GOBUILD) -o ../$(CLI) ./cmd/cli
	@rm -rf build

prod-cli: ## Production CLI only: struct-aligned, no wails/npm needed (Docker)
	@$(call need,betteralign)
	@$(MAKE) --no-print-directory align SRC="cmd/cli internal pkg go.mod go.sum"
	@echo "Building $(CLI)..."
	@cd build && $(GOBUILD) -o ../$(CLI) ./cmd/cli
	@rm -rf build

align:
	@echo "Preparing build directory..."
	@rm -rf build && mkdir -p bin build
	@tar -cf - --exclude=node_modules $(SRC) | tar -xf - -C build
	@echo "Optimizing struct field alignment..."
# betteralign exits non-zero whenever it has findings (even after -fix succeeds, and when
# already aligned), so `|| true` is required; alignment is best-effort here, not a gate.
	@cd build && betteralign -fix ./... >/dev/null 2>&1 || true

clean: ## Remove build artifacts
	@echo "Cleaning..."
	@rm -rf bin build

format: ## Format code (gofumpt)
	@$(call need,gofumpt)
	@echo "Formatting..."
	@gofumpt -w .

lint: ## Run linter (golangci-lint)
	@$(call need,golangci-lint)
	@echo "Linting..."
	@golangci-lint run ./...

lint-fix: ## Run linter with autofix
	@$(call need,golangci-lint)
	@echo "Linting with autofix..."
	@golangci-lint run --fix ./...

nil: ## Run nilaway nil-safety analysis
	@$(call need,nilaway)
	@echo "Running nilaway..."
	@nilaway ./...

test: ## Run tests (short)
	@echo "Testing..."
	@$(GO) test -v -short ./...

tidy: ## Tidy go.mod / go.sum
	@$(GO) mod tidy

setup-prod: ## Install build-time tools only (betteralign, needed by `make prod`)
	@echo "Installing build tools..."
	@$(GO) install github.com/dkorunic/betteralign/cmd/betteralign@$(BETTERALIGN)

setup-app: ## Install the wails3 CLI (needed by `make dev/app/prod`)
	@echo "Installing wails3..."
	@$(GO) install github.com/wailsapp/wails/v3/cmd/wails3@$(WAILS_VERSION)

setup: setup-prod setup-app ## Install all dev tools (build + wails, gofumpt, nilaway, golangci-lint)
	@echo "Installing dev tools..."
	@$(GO) install mvdan.cc/gofumpt@$(GOFUMPT)
	@$(GO) install go.uber.org/nilaway/cmd/nilaway@latest
	@$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI)

help: ## Show this help
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'
