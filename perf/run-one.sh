#!/bin/sh

set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
ROOT_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)
LOADTEST_ENV_FILE="$ROOT_DIR/perf/.env.loadtest"

action=${1:-full}
mode=${PERF_MODE:-valkey}
results_dir=${PERF_RESULTS_DIR:-"$ROOT_DIR/perf/results"}
base_url=${PERF_BASE_URL:-http://localhost:9081}
k6_base_url=${PERF_K6_BASE_URL:-http://scrapper:8081}
export HOST_UID=${HOST_UID:-$(id -u)}
export HOST_GID=${HOST_GID:-$(id -g)}

if [ -f "$LOADTEST_ENV_FILE" ]; then
    set -a
    # shellcheck source=/dev/null
    . "$LOADTEST_ENV_FILE"
    set +a
fi

compose() {
    docker compose \
        -f "$ROOT_DIR/docker-compose.yml" \
        -f "$ROOT_DIR/perf/compose.loadtest.yaml" \
        "$@"
}

normalize_mode() {
    case "$1" in
        no-cache)
            printf '%s\n' no-cache
            ;;
        valkey)
            printf '%s\n' valkey
            ;;
        csc | client-side-cache)
            printf '%s\n' client-side-cache
            ;;
        *)
            echo "unknown perf mode: $1" >&2
            exit 1
            ;;
    esac
}

mode=$(normalize_mode "$mode")

cache_enabled=true
client_side_enabled=false

case "$mode" in
    no-cache)
        cache_enabled=false
        ;;
    client-side-cache)
        client_side_enabled=true
        ;;
esac

wait_init_service() {
    service=$1
    attempt=0

    echo "==> waiting for $service"
    while :; do
        cid=$(compose ps --all -q "$service")
        if [ -z "$cid" ]; then
            attempt=$((attempt + 1))
            if [ "$attempt" -ge 120 ]; then
                echo "container for $service did not appear in time" >&2
                exit 1
            fi

            sleep 1
            continue
        fi

        state=$(docker inspect --format '{{.State.Status}}' "$cid")
        case "$state" in
            exited)
                code=$(docker inspect --format '{{.State.ExitCode}}' "$cid")
                if [ "$code" != "0" ]; then
                    echo "$service failed with exit code $code" >&2
                    docker logs "$cid"
                    exit 1
                fi

                return
                ;;
            running | created | restarting)
                sleep 1
                ;;
            *)
                sleep 1
                ;;
        esac
    done
}

reset_stack() {
    compose down -v --remove-orphans
}

up_stack() {
    mkdir -p "$results_dir"

    export VALKEY_BIND_ADDRESS=0.0.0.0
    export VALKEY_CLUSTER_ANNOUNCE_IP=$(docker network inspect bridge --format '{{(index .IPAM.Config 0).Gateway}}')
    export APP_SCRAPPER_CACHE_ENABLED=$cache_enabled
    export APP_SCRAPPER_CACHE_VALKEY_CLIENT_SIDE_ENABLED=$client_side_enabled

    compose up -d postgres kafka-1 kafka-2 kafka-3 schema-registry valkey-7000 valkey-7001 valkey-7002 metadata-mock
    compose up -d kafka-topic-init valkey-cluster-init

    wait_init_service kafka-topic-init
    wait_init_service valkey-cluster-init

    compose run --rm migrate
    compose up -d --build scrapper

    echo "==> waiting for scrapper /health"
    "$SCRIPT_DIR/wait-health.sh" "$base_url/health" 60 1 || {
        compose logs --tail=200 scrapper
        exit 1
    }
}

seed_db() {
    echo "==> seeding postgres via SQL"
    compose run --rm db-seed
}

run_load() {
    mkdir -p "$results_dir"

    compose run --rm -T \
        -e BASE_URL="$k6_base_url" \
        -e CHAT_COUNT="${PERF_CHAT_COUNT:-1000}" \
        -e CHAT_ID_START="${PERF_CHAT_ID_START:-1}" \
        -e VUS="${PERF_VUS:-8}" \
        -e RAMP_UP="${PERF_RAMP_UP:-1m}" \
        -e STAGE_DURATION="${PERF_STAGE_DURATION:-5m}" \
        -e GETS_PER_MUTATION="${PERF_GETS_PER_MUTATION:-100}" \
        -e MUTATION_POOL_SIZE="${PERF_MUTATION_POOL_SIZE:-16}" \
        -e REQUEST_TIMEOUT="${PERF_REQUEST_TIMEOUT:-5s}" \
        -e MODE="$mode" \
        -e SUMMARY_FILE="/perf/results/$mode-summary.json" \
        k6
}

build_report() {
    go run "$ROOT_DIR/perf/perfreport" \
        -results-dir "$results_dir" \
        -out "$results_dir/report.md"
}

case "$action" in
    reset)
        reset_stack
        ;;
    up)
        up_stack
        ;;
    seed)
        seed_db
        ;;
    run)
        run_load
        build_report
        ;;
    report)
        build_report
        ;;
    full)
        reset_stack
        up_stack
        seed_db
        run_load
        build_report
        ;;
    *)
        echo "unknown action: $action" >&2
        exit 1
        ;;
esac
