#!/bin/sh

set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)

if [ "${PERF_QUICK:-0}" = "1" ]; then
    export PERF_RAMP_UP=${PERF_QUICK_RAMP_UP:-15s}
    export PERF_STAGE_DURATION=${PERF_QUICK_STAGE_DURATION:-90s}
fi

for mode in no-cache valkey client-side-cache; do
    echo "==> running perf mode: $mode"
    PERF_MODE=$mode "$SCRIPT_DIR/run-one.sh" full
done
