COVERAGE_FILE ?= coverage.out

# Get all directories in cmd/ as available modules
MODULES := $(notdir $(wildcard cmd/*))
PROTO_FILES := $(wildcard api/grpc/*/v1/*.proto)
GO_MODULE := $(shell go list -m)
COMPOSE := docker compose
COMPOSE_ENV_FILE :=
GOLANGCI_LINT_VERSION ?= v2.10
MOCKERY_VERSION ?= v3.7.0

# Auto-load env vars from .env if file exists
ifneq (,$(wildcard .env))
include .env
export
COMPOSE_ENV_FILE := --env-file .env
endif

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
	@echo   make up - Run docker compose with services from docker-compose.yml
	@echo   make test - Run all tests with race and coverage
	@echo   make test-integration - Run integration tests in Docker (Testcontainers)
	@echo   make generate-grpc - Generate Go gRPC files from proto contracts
	@echo   make generate-mocks - Generate Mocks with Mockery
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

.PHONY: test-integration
test-integration:
	@go test -tags=integration -count=1 ./internal/integration/testcontainers/...

.PHONY: clean
clean:
	@$(RM_COVERAGE)

.PHONY: lint
lint:
	@golangci-lint --version && echo "golangci-lint -v run --fix ./..." || echo "golangci-lint not found"
	@golangci-lint -v run --fix ./...

.PHONY: up
up:
	@$(COMPOSE) $(COMPOSE_ENV_FILE) up --build

.PHONY: generate-grpc
generate-grpc:
	@protoc -I . --go_out=. --go_opt=module=$(GO_MODULE) --go-grpc_out=. --go-grpc_opt=module=$(GO_MODULE) $(PROTO_FILES)

.PHONY: generate-mocks
generate-mocks:
	go run github.com/vektra/mockery/v3@$(MOCKERY_VERSION)
