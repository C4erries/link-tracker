#!/bin/sh

set -eu

seed_host=127.0.0.1
ports="${VALKEY_7000_PORT:-7000} ${VALKEY_7001_PORT:-7001} ${VALKEY_7002_PORT:-7002}"
max_attempts="${VALKEY_CLUSTER_INIT_MAX_ATTEMPTS:-30}"
password="${VALKEY_PASSWORD:?VALKEY_PASSWORD is required}"

valkey_cli() {
	valkey-cli --no-auth-warning -a "$password" "$@"
}

echo "Waiting for Valkey nodes to answer PING..."

for port in $ports; do
	attempt=1
	while [ "$attempt" -le "$max_attempts" ]; do
		if valkey_cli -h "$seed_host" -p "$port" ping | grep -q PONG; then
			echo "Valkey node on port $port is ready"
			break
		fi

		if [ "$attempt" -eq "$max_attempts" ]; then
			echo "Valkey node on port $port did not become ready in time"
			exit 1
		fi

		attempt=$((attempt + 1))
		sleep 1
	done
done

echo "Checking current cluster state..."

if valkey_cli -h "$seed_host" -p "${VALKEY_7000_PORT:-7000}" cluster info 2>/dev/null | grep -q 'cluster_state:ok'; then
	echo "Valkey cluster is already healthy; skipping creation"
	exit 0
fi

known_nodes=$(
	valkey_cli -h "$seed_host" -p "${VALKEY_7000_PORT:-7000}" cluster info 2>/dev/null \
		| awk -F: '/cluster_known_nodes/ {gsub(/\r/, "", $2); print $2}'
)
slots_assigned=$(
	valkey_cli -h "$seed_host" -p "${VALKEY_7000_PORT:-7000}" cluster info 2>/dev/null \
		| awk -F: '/cluster_slots_assigned/ {gsub(/\r/, "", $2); print $2}'
)

if [ "${known_nodes:-1}" != "1" ] || [ "${slots_assigned:-0}" != "0" ]; then
	echo "Valkey cluster metadata already exists but cluster_state is not ok."
	echo "For a full local reset run: docker compose down -v"
	exit 1
fi

echo "Creating Valkey cluster with 3 primaries and no replicas..."

valkey_cli --cluster create \
	"$seed_host:${VALKEY_7000_PORT:-7000}" \
	"$seed_host:${VALKEY_7001_PORT:-7001}" \
	"$seed_host:${VALKEY_7002_PORT:-7002}" \
	--cluster-replicas 0 \
	--cluster-yes

echo "Waiting for cluster_state:ok..."

attempt=1
while [ "$attempt" -le "$max_attempts" ]; do
	if valkey_cli -h "$seed_host" -p "${VALKEY_7000_PORT:-7000}" cluster info | grep -q 'cluster_state:ok'; then
		echo "Valkey cluster is ready"
		exit 0
	fi

	if [ "$attempt" -eq "$max_attempts" ]; then
		echo "Valkey cluster did not become ready in time"
		exit 1
	fi

	attempt=$((attempt + 1))
	sleep 1
done
