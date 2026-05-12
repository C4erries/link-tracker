#!/bin/sh

set -eu

url=${1:?health url is required}
max_attempts=${2:-60}
sleep_sec=${3:-1}

attempt=0
until curl --fail --silent "$url" >/dev/null; do
    attempt=$((attempt + 1))
    if [ "$attempt" -ge "$max_attempts" ]; then
        echo "health check did not become ready: $url" >&2
        exit 1
    fi

    sleep "$sleep_sec"
done
