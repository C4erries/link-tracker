COVERAGE_FILE ?= coverage.out
MAKEFLAGS += --no-print-directory

# Auto-load env vars from .env if file exists
ifneq (,$(wildcard .env))
include .env
export
COMPOSE_ENV_FILE := --env-file .env
endif
export POSTGRES_DB POSTGRES_USER POSTGRES_PASSWORD
export PERF_BASE_URL PERF_K6_BASE_URL PERF_RESULTS_DIR PERF_CHAT_COUNT PERF_LINKS_PER_CHAT PERF_CHAT_ID_START
export PERF_VUS PERF_RAMP_UP PERF_STAGE_DURATION PERF_QUICK_RAMP_UP PERF_QUICK_STAGE_DURATION
export PERF_GETS_PER_MUTATION PERF_MUTATION_POOL_SIZE PERF_REQUEST_TIMEOUT PERF_MODE


# Get all directories in cmd/ as available modules
MODULES := $(notdir $(wildcard cmd/*))
PROTO_FILES := $(wildcard api/grpc/*/v1/*.proto)
GO_MODULE := $(shell go list -m)
COMPOSE := docker compose
COMPOSE_ENV_FILE :=
ENV_FILE ?= .env
ENV_EXAMPLE ?= .env.example
ENV_GENERATED ?= .env.generated
GOLANGCI_LINT_VERSION ?= v2.10
MOCKERY_VERSION ?= v3.7.0
CPU_COUNT ?= $(shell getconf _NPROCESSORS_ONLN 2>/dev/null || nproc 2>/dev/null || echo 4)
POSTGRES_DB ?= scrapper
POSTGRES_USER ?= postgres
POSTGRES_PASSWORD ?= postgres
PERF_BASE_URL ?= http://localhost:9081
PERF_K6_BASE_URL ?= http://scrapper:8081
PERF_RESULTS_DIR ?= perf/results
PERF_CHAT_COUNT ?= 1000
PERF_LINKS_PER_CHAT ?= 100
PERF_CHAT_ID_START ?= 1
PERF_VUS ?= $(shell expr $(CPU_COUNT) \* 2)
PERF_RAMP_UP ?= 1m
PERF_STAGE_DURATION ?= 5m
PERF_QUICK_RAMP_UP ?= 15s
PERF_QUICK_STAGE_DURATION ?= 90s
PERF_GETS_PER_MUTATION ?= 100
PERF_MUTATION_POOL_SIZE ?= 16
PERF_REQUEST_TIMEOUT ?= 5s
PERF_CACHE_ENABLED ?= true
PERF_CLIENT_SIDE_ENABLED ?= false
PERF_MODE ?= csc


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
	@echo   make perf-reset - Drop perf stack and volumes
	@echo   make perf-up - Start perf stack for PERF_MODE
	@echo   make perf-seed - Seed PostgreSQL for load testing
	@echo   make perf-run - Run k6 for PERF_MODE and rebuild report
	@echo   make perf-report - Rebuild Markdown comparison report
	@echo   make perf-no-cache - Full no-cache perf cycle
	@echo   make perf-valkey - Full Valkey perf cycle
	@echo   make perf-csc - Full client-side-cache perf cycle
	@echo   make perf-all - Run all perf modes sequentially
	@echo   make perf-all-quick - Run all perf modes sequentially with short timings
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
up: env-generate
	@$(COMPOSE) --env-file $(ENV_GENERATED) up --build

# Build $(ENV_GENERATED): start from the committed $(ENV_EXAMPLE) defaults, then
# override with whatever is set in $(ENV_FILE). Keep only secrets/overrides in
# $(ENV_FILE) — everything else comes from the example. Keys present only in
# $(ENV_FILE) are appended. $(ENV_GENERATED) is gitignored (may contain secrets).
.PHONY: env-generate
env-generate:
	@if [ -f $(ENV_FILE) ]; then \
		awk -F= 'NR==FNR{if($$0!~/^[ \t]*#/&&$$0~/=/){k=$$1;sub(/^[ \t]+/,"",k);sub(/[ \t]*$$/,"",k);o[k]=substr($$0,index($$0,"=")+1);ord[++m]=k}next} {if($$0!~/^[ \t]*#/&&$$0~/=/){k=$$1;sub(/^[ \t]+/,"",k);sub(/[ \t]*$$/,"",k);if(k in o){print k"="o[k];u[k]=1;next}}print} END{for(i=1;i<=m;i++){k=ord[i];if(!(k in u)){if(!h){print"";print"# --- extra overrides from $(ENV_FILE) ---";h=1}print k"="o[k]}}}' $(ENV_FILE) $(ENV_EXAMPLE) > $(ENV_GENERATED); \
	else \
		cp $(ENV_EXAMPLE) $(ENV_GENERATED); \
	fi
	@echo ">> $(ENV_GENERATED) built from $(ENV_EXAMPLE) + $(ENV_FILE)"

.PHONY: generate-grpc
generate-grpc:
	@protoc -I . --go_out=. --go_opt=module=$(GO_MODULE) --go-grpc_out=. --go-grpc_opt=module=$(GO_MODULE) $(PROTO_FILES)

.PHONY: generate-mocks
generate-mocks:
	go run github.com/vektra/mockery/v3@$(MOCKERY_VERSION)

.PHONY: perf-reset
perf-reset:
	@./perf/run-one.sh reset

.PHONY: perf-up
perf-up:
	@PERF_MODE=$(PERF_MODE) ./perf/run-one.sh up

.PHONY: perf-seed
perf-seed:
	@PERF_MODE=$(PERF_MODE) ./perf/run-one.sh seed

.PHONY: perf-run
perf-run:
	@PERF_MODE=$(PERF_MODE) ./perf/run-one.sh run

.PHONY: perf-report
perf-report:
	@./perf/run-one.sh report

.PHONY: perf-no-cache
perf-no-cache:
	@PERF_MODE=no-cache ./perf/run-one.sh full

.PHONY: perf-valkey
perf-valkey:
	@PERF_MODE=valkey ./perf/run-one.sh full

.PHONY: perf-csc
perf-csc:
	@PERF_MODE=client-side-cache ./perf/run-one.sh full

.PHONY: perf-all
perf-all:
	@./perf/run-all.sh

.PHONY: perf-all-quick
perf-all-quick:
	@PERF_QUICK=1 ./perf/run-all.sh
