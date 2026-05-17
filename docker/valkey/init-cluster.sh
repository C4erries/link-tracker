#!/bin/sh

set -eu

nodes="${VALKEY_CLUSTER_NODES:-valkey-7000:7000 valkey-7001:7001 valkey-7002:7002}"
max_attempts="${VALKEY_CLUSTER_INIT_MAX_ATTEMPTS:-30}"
password="${VALKEY_PASSWORD:?VALKEY_PASSWORD is required}"

# shellcheck disable=SC2086
set -- $nodes
seed="$1"
seed_host="${seed%:*}"
seed_port="${seed#*:}"

valkey_cli() {
	valkey-cli --no-auth-warning -a "$password" "$@"
}

echo "Waiting for Valkey nodes to answer PING..."

for node in $nodes; do
	host="${node%:*}"
	port="${node#*:}"
	attempt=1
	while [ "$attempt" -le "$max_attempts" ]; do
		if valkey_cli -h "$host" -p "$port" ping 2>/dev/null | grep -q PONG; then
			echo "Valkey node $host:$port is ready"
			break
		fi

		if [ "$attempt" -eq "$max_attempts" ]; then
			echo "Valkey node $host:$port did not become ready in time"
			exit 1
		fi

		attempt=$((attempt + 1))
		sleep 1
	done
done

echo "Checking current cluster state..."

if valkey_cli -h "$seed_host" -p "$seed_port" cluster info 2>/dev/null | grep -q 'cluster_state:ok'; then
	echo "Valkey cluster is already healthy; skipping creation"
	exit 0
fi

known_nodes=$(
	valkey_cli -h "$seed_host" -p "$seed_port" cluster info 2>/dev/null \
		| awk -F: '/cluster_known_nodes/ {gsub(/\r/, "", $2); print $2}'
)
slots_assigned=$(
	valkey_cli -h "$seed_host" -p "$seed_port" cluster info 2>/dev/null \
		| awk -F: '/cluster_slots_assigned/ {gsub(/\r/, "", $2); print $2}'
)

if [ "${known_nodes:-1}" != "1" ] || [ "${slots_assigned:-0}" != "0" ]; then
	echo "Valkey cluster metadata already exists but cluster_state is not ok."
	echo "For a full local reset run: docker compose down -v"
	exit 1
fi

echo "Creating Valkey cluster with 3 primaries and no replicas..."

# shellcheck disable=SC2086
valkey_cli --cluster create \
	$nodes \
	--cluster-replicas 0 \
	--cluster-yes

echo "Waiting for cluster_state:ok..."

attempt=1
while [ "$attempt" -le "$max_attempts" ]; do
	if valkey_cli -h "$seed_host" -p "$seed_port" cluster info | grep -q 'cluster_state:ok'; then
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
