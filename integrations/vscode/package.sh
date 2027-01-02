#!/bin/sh
# Makes the install file dist/zingatia-<version>.vsix from the built extension. It needs no network after the first test run.
# Install the file with: code --install-extension dist/zingatia-<version>.vsix
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)

# The tests build out/, and a file of an extension that fails must not go to a person.
sh "$here/test.sh" > /dev/null || {
	echo "The tests fail. Run sh integrations/vscode/test.sh to see the cause." >&2
	exit 1
}
docker run --rm \
	--memory 1g \
	--network none \
	--user "$(id -u):$(id -g)" \
	--volume "$here:/src" \
	--volume "$repo/LICENSE:/legal/LICENSE:ro" \
	--volume "$repo/NOTICE:/legal/NOTICE:ro" \
	--workdir /src \
	node:22-alpine node out/tools/vsix.js . /legal dist
