#!/bin/sh
# Builds the extension and runs its tests in the node image, because the host has no Node.
# The tests use a false zing program. They cannot start a real VS Code.
here=$(cd "$(dirname "$0")" && pwd)

node() {
	network=$1
	shift
	docker run --rm \
		--env HOME=/tmp \
		--env npm_config_cache=/src/.npm \
		--env npm_config_update_notifier=false \
		--memory 1g \
		--network "$network" \
		--user "$(id -u):$(id -g)" \
		--volume "$here:/src" \
		--workdir /src \
		node:22-alpine "$@"
}

# Only a new lock file needs the network. A bridge container can keep an old DNS server, so npm uses the host network.
if ! cmp -s "$here/package-lock.json" "$here/node_modules/.lock"; then
	node host npm ci --no-audit --no-fund --prefer-offline || exit 1
	cp "$here/package-lock.json" "$here/node_modules/.lock"
fi
node none npm test --silent
