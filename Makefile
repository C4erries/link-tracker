COVERAGE_FILE ?= coverage.out

# Get all directories in cmd/ as available modules
MODULES := $(notdir $(wildcard cmd/*))

# Auto-load env vars from .env if file exists
ifneq (,$(wildcard .env))
include .env
endif

# Backward-compatible alias for local .env naming
APP_TELEGRAM_TOKEN ?= $(TG_BOT_TOKEN)

export APP_TELEGRAM_TOKEN
export APP_POLL_TIMEOUT_SEC

ifeq ($(OS),Windows_NT)
RM_COVERAGE = if exist $(COVERAGE_FILE) del /q $(COVERAGE_FILE)
else
RM_COVERAGE = rm -f $(COVERAGE_FILE)
endif

# Help target - display usage information
.PHONY: help
help:
	@echo Available commands:
	@echo   make build - Build all modules
	@echo   make build_bot - Build one module from cmd/bot
	@echo   make run_bot - Run one module from cmd/bot
	@echo   make test - Run all tests with race and coverage
	@echo Modules: $(MODULES)

.PHONY: build
build: $(addprefix build_,$(MODULES))

# Convenience targets for building individual modules
.PHONY: $(addprefix build_,$(MODULES))
$(addprefix build_,$(MODULES)):
	@echo Building module: $(subst build_,,$@)
	@go build ./cmd/$(subst build_,,$@)

# Convenience targets for running individual modules
.PHONY: $(addprefix run_,$(MODULES))
$(addprefix run_,$(MODULES)):
	@echo Running module: $(subst run_,,$@)
	@go run ./cmd/$(subst run_,,$@)

## test: run all tests
.PHONY: test
test:
	@go test -coverpkg=./... --race -count=1 -coverprofile='$(COVERAGE_FILE)' ./...
	@go tool cover -func='$(COVERAGE_FILE)'

.PHONY: clean
clean:
	@$(RM_COVERAGE)

.PHONY: lint
lint:
	@golangci-lint --version && echo "golangci-lint -v run --fix ./..." || echo "golangci-lint not found"
	@golangci-lint -v run --fix ./...
